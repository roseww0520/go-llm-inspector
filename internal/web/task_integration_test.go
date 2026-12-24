package web

import (
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/task"
	"gorm.io/gorm"
)

type apiCall func(string, string, string, obj, ...int) any

func awaitTask(t *testing.T, db *gorm.DB, id uint64, cond func(task.Task) bool) task.Task {
	t.Helper()
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	var x task.Task
	for {
		if err := db.First(&x, id).Error; err != nil {
			t.Fatal(err)
		}
		if cond(x) {
			return x
		}
		select {
		case <-timer.C:
			t.Fatalf("task %d stuck in %s %d/%d", id, x.Status, x.Completed, x.Total)
		case <-tick.C:
		}
	}
}
func inspectAPI(t *testing.T, call apiCall, admin, alice string, mid int, db *gorm.DB, s *task.Service, cat *catalog.Service, cfg task.Config, l *slog.Logger) {
	t.Helper()
	ctx := t.Context()
	msg := obj{"name": "inspection", "model_ids": []int{mid}, "case_codes": []string{"chat_basic", "stream_basic", "ttft", "stream_done", "usage_basic", "usage_stream"}, "concurrency": 2}
	call("", "GET", "/inspection-cases", nil, 401)
	call(alice, "GET", "/inspection-cases?enabled=true&category=usage", nil)
	call(alice, "POST", "/tasks/preview", msg)
	out := call(alice, "POST", "/tasks", msg, 202).(obj)
	id := uint64(out["task_id"].(float64))
	done := func(x task.Task) bool { return x.FinishedAt != nil }
	result := awaitTask(t, db, id, done)
	if result.Status != "completed" || result.Passed != 6 {
		t.Fatalf("task=%s reason=%s pass=%d", result.Status, result.ErrorCode, result.Passed)
	}
	path := fmt.Sprintf("/tasks/%d", id)
	for _, suffix := range []string{"", "/results", "/progress", "/report", "/comparison", "/export?format=csv", "/export?format=json"} {
		call(admin, "GET", path+suffix, nil, 404)
	}
	call(admin, "POST", path+"/cancel", nil, 404)
	call(alice, "POST", path+"/cancel", nil, 409)
	call(alice, "GET", "/admin"+path+"/report", nil, 403)
	call(alice, "GET", "/tasks?user_id=1", nil, 403)
	call(alice, "GET", "/tasks?keyword=inspection&from=2020-01-01T00:00:00Z", nil)
	call(admin, "GET", "/admin/tasks?status=completed", nil)
	call(admin, "GET", "/admin"+path, nil)
	r := call(admin, "GET", "/admin"+path+"/report", nil).(obj)
	if r["actual_request_count"] != float64(2) || r["total_tokens"] != float64(14) {
		t.Fatal("double counting")
	}
	call(alice, "GET", path+"/progress", nil)
	call(alice, "GET", path+"/comparison", nil)
	resultID := call(alice, "GET", path+"/results?status=passed&case_code=chat_basic", nil).(obj)["items"].([]any)[0].(obj)["id"]
	detail := fmt.Sprintf("/results/%.0f", resultID)
	call(alice, "GET", path+detail, nil)
	call(admin, "GET", path+detail, nil, 404)
	call(alice, "GET", path+"/results/0", nil, 400)
	call(alice, "GET", path+"/export?format=other", nil, 400)
	msg["case_codes"] = []string{"invalid"}
	call(alice, "POST", "/tasks", msg, 400)
	msg["case_codes"] = []string{"chat_basic"}
	msg["base_url"] = "http://mock:9090"
	call(alice, "POST", "/tasks", msg, 400)
	delete(msg, "base_url")
	msg["model_ids"] = []int{999999}
	call(alice, "POST", "/tasks", msg, 404)
	msg["model_ids"] = []int{mid}
	modelStatus := fmt.Sprintf("/admin/models/%d/status", mid)
	call(admin, "PATCH", modelStatus, obj{"enabled": false})
	call(alice, "POST", "/tasks", msg, 404)
	call(admin, "PATCH", modelStatus, obj{"enabled": true})
	route, e := cat.Resolve(ctx, uint64(mid))
	if e != nil {
		t.Fatal(e)
	}
	providerStatus := fmt.Sprintf("/admin/providers/%d/status", route.Provider.ID)
	call(admin, "PATCH", providerStatus, obj{"enabled": false})
	call(alice, "POST", "/tasks", msg, 409)
	call(admin, "PATCH", providerStatus, obj{"enabled": true})
	msg["task_timeout_ms"] = 15
	deadline := call(alice, "POST", "/tasks", msg, 202).(obj)
	expired := awaitTask(t, db, uint64(deadline["task_id"].(float64)), done)
	if expired.Status != "failed" || expired.ErrorCode != "TASK_TIMEOUT" || expired.Total != expired.Completed {
		t.Fatal("task deadline")
	}
	call(alice, "GET", fmt.Sprintf("/tasks/%d", expired.ID)+detail, nil, 404)

	// 使用真实用户行锁验证并发幂等。
	actor := store.Actor{ID: 1, Version: 1, RequestID: "test"}
	input := task.Input{Name: "idem", Models: []uint64{uint64(mid)}, Cases: []string{"models_list", "chat_basic", "stream_basic", "chat_multi_turn", "chat_parameters"}, Concurrency: 1}
	var wg sync.WaitGroup
	ids := make(chan uint64, 4)
	for range 4 {
		wg.Go(func() {
			x, e := s.Create(ctx, actor, input, "duplicate")
			if e != nil {
				t.Error("idempotency", e)
			}
			ids <- x.ID
		})
	}
	wg.Wait()
	close(ids)
	first := <-ids
	for v := range ids {
		if v != first {
			t.Fatal("duplicate tasks")
		}
	}
	otherPath := fmt.Sprintf("/tasks/%d", first)
	for _, suffix := range []string{"", "/results", "/report", "/export?format=csv", "/export?format=json"} {
		call(alice, "GET", otherPath+suffix, nil, 404)
	}
	call(alice, "POST", otherPath+"/cancel", nil, 404)
	input.Name = "other"
	if _, e := s.Create(ctx, actor, input, "duplicate"); e != apperror.Conflict {
		t.Fatal("key conflict")
	}
	awaitTask(t, db, first, func(x task.Task) bool { return x.Completed >= 1 })
	call(admin, "POST", fmt.Sprintf("/admin/tasks/%d/cancel", first), nil)
	call(admin, "POST", fmt.Sprintf("/tasks/%d/cancel", first), nil)
	x := awaitTask(t, db, first, done)
	if x.Status != "cancelled" || x.Passed == 0 || x.Cancelled == 0 || x.Completed != x.Total {
		t.Fatal("cancel did not retain completed cases")
	}

	// 在没有后台线程时准备排队、写入失败和进程异常中断快照。
	s.Stop()
	s.Stop()
	faultReport(t, db, cat, cfg, l, uint64(mid))
	cold := task.New(db, cfg, cat, l)
	broken := actor
	broken.RequestID = string(make([]byte, 100))
	if _, e := cold.Create(ctx, broken, input, "rollback"); e == nil {
		t.Fatal("expected audit failure")
	}
	var count int64
	if db.Model(&task.Task{}).Where("idempotency_key='rollback'").Count(&count).Error != nil || count != 0 {
		t.Fatal("partial task")
	}
	q, e := cold.Create(ctx, actor, input, "queued")
	if e != nil {
		t.Fatal(e)
	}
	if y, e := cold.Cancel(ctx, actor, false, q.ID); e != nil || y.Status != "cancelled" || y.Cancelled != 5 {
		t.Fatal("queued cancel")
	}
	stale, e := cold.Create(ctx, actor, input, "stale")
	if e != nil {
		t.Fatal(e)
	}
	if db.Model(&stale).Update("status", "running").Error != nil {
		t.Fatal("seed interrupted")
	}
	if db.Model(&task.Result{}).Where("task_id=? AND case_code='chat_basic'", stale.ID).Update("status", "passed").Error != nil {
		t.Fatal("seed pass")
	}
	if db.Model(&task.Execution{}).Where("task_id=? AND execution_type='chat'", stale.ID).Updates(map[string]any{"status": "success", "attempted": true}).Error != nil {
		t.Fatal("seed success")
	}
	resume, e := cold.Create(ctx, actor, input, "resume")
	if e != nil {
		t.Fatal(e)
	}
	// 已入队任务应在重新解析目标时识别后来禁用的模型。
	call(admin, "PATCH", modelStatus, obj{"enabled": false})
	fresh := task.New(db, cfg, cat, l)
	if e := fresh.StartScheduler(ctx); e != nil {
		t.Fatal(e)
	}
	defer fresh.Stop()
	if z := awaitTask(t, db, stale.ID, done); z.Status != "interrupted" || z.Passed != 1 || z.Errors != 4 {
		t.Fatal("restart lost results")
	}
	if z := awaitTask(t, db, resume.ID, done); z.Status != "completed" || z.Skipped != 5 {
		t.Fatal("resume with disabled model")
	}
	call(admin, "PATCH", modelStatus, obj{"enabled": true})
	again, e := fresh.Create(ctx, actor, input, "again")
	if e != nil {
		t.Fatal(e)
	}
	if z := awaitTask(t, db, again.ID, done); z.Status != "completed" || z.Passed != 5 {
		t.Fatal("re-enabled model")
	}
	if db.Model(&task.Execution{}).Where("task_id=? AND attempted", stale.ID).Count(&count).Error != nil || count != 1 {
		t.Fatal("replayed external request")
	}
}
