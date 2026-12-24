package web

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/report"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/task"
	"go-llm-inspector/internal/upstream"
)

// 场景只在临时测试库中由测试代码注入，REST 请求没有故障开关。
type isolatedFault struct {
	cat    *catalog.Service
	client upstream.Client
}

func (r isolatedFault) Resolve(ctx context.Context, id uint64) (catalog.Route, error) {
	v, err := r.cat.Resolve(ctx, id)
	if err == nil && v.Provider.Mock {
		v.Client = r.client
	}
	return v, err
}
func faultReport(t *testing.T, db *gorm.DB, cat *catalog.Service, cfg task.Config, l *slog.Logger, mid uint64) {
	cl, err := upstream.NewMock(upstream.Config{BaseURL: "http://127.0.0.1:49090", Scenario: "missing_done"})
	if err != nil {
		t.Fatal(err)
	}
	defer cl.CloseIdleConnections()
	svc := task.New(db, cfg, isolatedFault{cat, cl}, l)
	if err := svc.StartScheduler(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer svc.Stop()
	a := store.Actor{ID: 1, Version: 1, RequestID: "fault"}
	in := task.Input{Name: "local-fault", Concurrency: 1, Models: []uint64{mid}, Cases: []string{"stream_basic", "stream_done", "ttft"}}
	x, err := svc.Create(t.Context(), a, in, "missing-done")
	if err != nil {
		t.Fatal(err)
	}
	awaitTask(t, db, x.ID, func(v task.Task) bool { return v.FinishedAt != nil })
	current, rs, es, err := svc.Snapshot(t.Context(), 1, false, x.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := report.Build(current, rs, es)
	if r.Status != "completed" || r.RequiredFailed != 1 || r.Score == nil || *r.Score != 50 || r.Requests != 1 || r.Failed != 1 || r.Models[0].Issues[0].Reason != "SSE_DONE_MISSING" {
		t.Fatal("protocol failure report")
	}
	svc.Stop()
	normal, err := upstream.NewMock(upstream.Config{BaseURL: "http://127.0.0.1:49090"})
	if err != nil {
		t.Fatal(err)
	}
	defer normal.CloseIdleConnections()
	for _, mode := range []string{"cancel", "shutdown"} {
		testInFlight(t, db, cat, cfg, l, mid, normal, a, mode)
	}
}

// 等 Mock 真正返回后再设屏障，让取消和最终写回竞争同一个任务行锁。
type heldChat struct {
	upstream.Client
	arrived, release chan struct{}
}

func (c heldChat) Chat(ctx context.Context, in upstream.Request) (upstream.Reply, upstream.Metrics, error) {
	reply, m, err := c.Client.Chat(ctx, in)
	close(c.arrived)
	select {
	case <-ctx.Done():
	case <-c.release:
	}
	return reply, m, err
}
func testInFlight(t *testing.T, db *gorm.DB, cat *catalog.Service, cfg task.Config, l *slog.Logger, mid uint64, client upstream.Client, a store.Actor, mode string) {
	t.Helper()
	ctx, end := context.WithTimeout(t.Context(), 5*time.Second)
	defer end()
	h := heldChat{client, make(chan struct{}), make(chan struct{})}
	s := task.New(db, cfg, isolatedFault{cat, h}, l)
	if err := s.StartScheduler(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	x, err := s.Create(ctx, a, task.Input{Name: mode, Concurrency: 1, Models: []uint64{mid}, Cases: []string{"chat_basic"}}, mode)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.arrived:
	case <-ctx.Done():
		t.Fatal("no in-flight request")
	}
	want := "interrupted"
	if mode == "cancel" {
		returned := make(chan error, 1)
		go func() {
			<-h.release
			_, err := s.Cancel(ctx, a, false, x.ID)
			returned <- err
		}()
		close(h.release)
		switch err := <-returned; err {
		case nil:
			want = "cancelled"
		case apperror.Conflict:
			want = "completed"
		default:
			t.Fatal(err)
		}
	} else {
		s.BeginShutdown()
		s.Stop()
	}
	got := awaitTask(t, db, x.ID, func(y task.Task) bool { return y.FinishedAt != nil })
	if got.Status != want || got.Completed != 1 || got.Passed != 1 {
		t.Fatalf("%s: status=%s counts=%d/%d", mode, got.Status, got.Passed, got.Completed)
	}
}
