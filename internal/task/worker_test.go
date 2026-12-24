package task

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestBoundedPool(t *testing.T) {
	cfg := Config{Global: 4, Workers: 5, Queue: 5, PerProvider: 2, PerUser: 2}
	gate := make(chan struct{})
	ready := make(chan uint64, 6)
	var current, peak atomic.Int32
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	p := newPool(cfg, func(j job) error {
		n := current.Add(1)
		defer current.Add(-1)
		for v := peak.Load(); n > v; v = peak.Load() {
			if peak.CompareAndSwap(v, n) {
				break
			}
		}
		ready <- j.task.ID
		select {
		case <-ctx.Done():
		case <-gate:
		}
		if j.task.ID == 1 {
			panic("isolated")
		}
		return nil
	})
	defer p.close()
	var bs []*batch
	for i := range 3 {
		b := &batch{task: Task{ID: uint64(i + 1), UserID: uint64(i / 2), Concurrency: 2}, ctx: ctx}
		for range 3 {
			b.pending = append(b.pending, Execution{ProviderID: uint64(i / 2)})
		}
		bs = append(bs, b)
	}
	for p.dispatch(bs) {
	}
	if p.total != 4 || bs[0].active != 1 || bs[1].active != 1 || bs[2].active != 2 {
		t.Fatal("limits or fairness")
	}
	for range 4 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("workers blocked")
		}
	}
	close(gate)
	failures := 0
	for range 4 {
		select {
		case c := <-p.done:
			p.release(bs[c.job.task.ID-1], c)
			if c.err != nil {
				failures++
			}
		case <-ctx.Done():
			t.Fatal("leak")
		}
	}
	cancel()
	if p.dispatch(bs) || p.total != 0 || failures != 1 || peak.Load() != 4 {
		t.Fatal("cancel, panic or bound")
	}
	t.Logf("observed peak=%d, per task=1/1/2, per provider=2/2", peak.Load())
}
func TestQueueFull(t *testing.T) {
	p := pool{cfg: Config{Global: 3, Workers: 3, PerUser: 2, PerProvider: 2}, jobs: make(chan job, 1), users: map[uint64]int{}, providers: map[uint64]int{}}
	b := &batch{task: Task{Concurrency: 2}, pending: make([]Execution, 2), ctx: t.Context()}
	bs := []*batch{b}
	if !p.dispatch(bs) || p.dispatch(bs) || len(b.pending) != 1 {
		t.Fatal("lost pending job")
	}
	<-p.jobs
	if !p.dispatch(bs) {
		t.Fatal("no redispatch")
	}
}
func TestConfig(t *testing.T) {
	for _, key := range []string{"WORKERS", "CASE_TIMEOUT", "ALLOW_EXTERNAL"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("INSPECTOR_"+key, "-5")
			if _, e := Load(); e == nil {
				t.Fatal("bad config")
			}
		})
	}
}
