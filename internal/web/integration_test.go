package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/cache"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/config"
	"go-llm-inspector/internal/database"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/task"
	"go-llm-inspector/internal/upstream"
	"go-llm-inspector/internal/user"
)

type obj = map[string]any

// 只在指定的临时库运行，拒绝对已有账号的库做初始化。
func TestManagement(t *testing.T) {
	if os.Getenv("INSPECTOR_INTEGRATION") != "1" {
		t.Skip("requires fresh compose.test.yaml")
	}
	cfg, err := config.Load()
	if err != nil || cfg.Name != "inspector_test" || cfg.Host != "127.0.0.1" || cfg.DBPort != "40306" || cfg.User != "tester" || os.Getenv("REDIS_ADDR") != "127.0.0.1:40379" {
		t.Fatal("not isolated")
	}
	ctx := t.Context()
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	var n int64
	if db.Model(&store.User{}).Count(&n).Error != nil || n != 0 {
		t.Fatal("expected migrated empty test DB")
	}
	rc, e := cache.Open()
	if e != nil {
		t.Fatal(e)
	}
	defer rc.Close()
	repo := store.New(db)
	secret := make([]byte, 32)
	rand.Read(secret)
	tokens, _ := auth.New(hex.EncodeToString(secret), "")
	us := user.New(repo, tokens)
	password, next := rand.Text(), rand.Text()
	if us.Bootstrap(ctx, password) != nil || us.Bootstrap(ctx, next) == nil {
		t.Fatal("bootstrap")
	}
	const origin = "http://127.0.0.1:49090"
	cat, e := catalog.New(repo, origin, "https://example.invalid=TEST_REFERENCE")
	if e != nil {
		t.Fatal(e)
	}
	defer cat.Close()
	billing := &budget.Service{DB: db, Redis: rc}
	if err := cat.ConfigureBilling(billing, "", rand.Text()); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.ReleaseMode)
	var logs bytes.Buffer
	r := gin.New()
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	records := calllog.New(db, logger)
	tc, err := task.Load()
	if err != nil {
		t.Fatal(err)
	}
	tasks := task.New(db, tc, cat, logger)
	if err := tasks.StartScheduler(ctx); err != nil {
		t.Fatal(err)
	}
	defer tasks.Stop()
	Register(r, logger, us, cat, cache.NewLimiter(rc, time.Second), cache.Limits{Login: 100, Admin: 500, User: 200}, records, tasks)
	call := func(token, method, path string, input obj, want ...int) any {
		t.Helper()
		b, _ := json.Marshal(input)
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var env obj
		if json.Unmarshal(w.Body.Bytes(), &env) != nil || env["request_id"] == nil {
			t.Errorf("bad envelope %s", path)
			return nil
		}
		for _, x := range []string{"password_hash", password, next, "TEST_REFERENCE", "secret_ref"} {
			if strings.Contains(w.Body.String(), x) {
				t.Error("sensitive response")
			}
		}
		if len(want) == 0 {
			want = []int{200}
		}
		for _, status := range want {
			if status == w.Code {
				return env["data"]
			}
		}
		t.Errorf("%s %s got HTTP %d, code %v, want %v", method, path, w.Code, env["code"], want)
		return nil
	}
	login := func(name, p string) string {
		return call("", "POST", "/auth/login", obj{"username": name, "password": p}).(obj)["access_token"].(string)
	}
	badLogin := func(name, p string) { call("", "POST", "/auth/login", obj{"username": name, "password": p}, 401) }
	badLogin("unknown", password)
	badLogin("admin", next)
	admin := login("admin", password)
	call(admin, "GET", "/auth/me", nil)
	call("bad", "GET", "/auth/me", nil, 401)
	call(admin, "PATCH", "/admin/users/1/status", obj{"status": "disabled"}, 403)
	call(admin, "PUT", "/admin/users/1", obj{"role": "user"}, 409)
	for _, path := range []string{"/admin/users?page=0", "/admin/providers?page_size=101", "/admin/models?enabled=no", "/admin/models?provider_id=0", "/admin/users/bad"} {
		call(admin, "GET", path, nil, 400)
	}
	call(admin, "POST", "/admin/users", obj{"extra": 1}, 400)
	call(admin, "POST", "/admin/users", obj{"username": "x"}, 400)
	parallel := func(fn func()) {
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(fn)
		}
		wg.Wait()
	}
	account := obj{"username": "alice", "password": password, "role": "user"}
	parallel(func() { call(admin, "POST", "/admin/users", account, 200, 409) })
	userPage := call(admin, "GET", "/admin/users?q=alice", nil).(obj)
	if userPage["total"] != float64(1) {
		t.Fatal("duplicate users")
	}
	uid := int(userPage["items"].([]any)[0].(obj)["id"].(float64))
	up := fmt.Sprintf("/admin/users/%d", uid)
	call(admin, "GET", up, nil)
	alice := login("alice", password)
	call(alice, "GET", "/admin/providers", nil, 403)
	call(alice, "PUT", "/auth/password", obj{"old_password": next, "new_password": next}, 401)
	call(alice, "PUT", "/auth/password", obj{"old_password": password, "new_password": next})
	call(alice, "GET", "/auth/me", nil, 401)
	alice = login("alice", next)
	call(admin, "POST", up+"/reset-password", obj{"new_password": password})
	call(alice, "GET", "/auth/me", nil, 401)
	alice = login("alice", password)
	call(admin, "PATCH", up+"/status", obj{"status": "disabled"})
	badLogin("alice", password)
	call(alice, "GET", "/auth/me", nil, 401)
	call(admin, "PATCH", up+"/status", obj{"status": "enabled"})
	alice = login("alice", password)
	const providers = "/admin/providers"
	const models = "/admin/models"
	p := obj{"name": "local", "protocol": "openai_compatible", "base_url": origin, "enabled": true, "timeout_ms": 3000}
	p["secret_ref"] = "DB_PASSWORD"
	call(admin, "POST", providers, p, 400)
	delete(p, "secret_ref")
	p["base_url"] = "http://other.invalid"
	call(admin, "POST", providers, p, 400)
	p["base_url"] = origin
	parallel(func() { call(admin, "POST", providers, p, 200, 409) })
	list := call(admin, "GET", providers+"?q=local&enabled=true", nil).(obj)
	if list["total"] != float64(1) {
		t.Fatal("provider count")
	}
	pid := int(list["items"].([]any)[0].(obj)["id"].(float64))
	path := fmt.Sprintf("%s/%d", providers, pid)
	call(admin, "GET", path, nil)
	p["priority"] = 20
	call(admin, "PUT", path, p)
	syncPath := path + "/sync-models"
	var added, skipped float64
	var mu sync.Mutex
	parallel(func() {
		result := call(admin, "POST", syncPath, nil).(obj)
		mu.Lock()
		defer mu.Unlock()
		added += result["added"].(float64)
		skipped += result["skipped"].(float64)
	})
	if added != 3 || skipped != 9 {
		t.Fatal("sync not idempotent")
	}
	call(admin, "DELETE", path, nil, 409)
	visible := func(want int) {
		data := call(alice, "GET", "/models", nil).([]any)
		if len(data) != want {
			t.Errorf("want %d available, got %d", want, len(data))
		}
		for _, item := range data {
			if len(item.(obj)) != 6 {
				t.Error("fields leaked")
			}
		}
	}
	visible(3)
	ml := call(admin, "GET", fmt.Sprintf("%s?q=mock-gpt&provider_id=%d", models, pid), nil).(obj)
	mid := int(ml["items"].([]any)[0].(obj)["id"].(float64))
	mp := fmt.Sprintf("%s/%d", models, mid)
	inspectAPI(t, call, admin, alice, mid, db, tasks, cat, tc, logger)
	prompt := rand.Text()
	msg := obj{"model_id": mid, "messages": []obj{{"role": "user", "content": prompt}}}
	call("", "POST", "/chat", msg, 401)
	result := call(alice, "POST", "/chat", msg).(obj)
	if result["model"] != "mock-gpt" || result["metrics"].(obj)["ttft_ms"] != nil {
		t.Fatal("normal chat")
	}
	filters := fmt.Sprintf("?page_size=1&model_id=%d&provider_id=%d&stream=false&status=success&from=2000-01-01T00:00:00Z&to=2100-01-01T00:00:00Z", mid, pid)
	logsPage := call(alice, "GET", "/call-logs"+filters, nil).(obj)
	if logsPage["total"] != float64(1) {
		t.Fatal("filtered history")
	}
	row := logsPage["items"].([]any)[0].(obj)
	detail := fmt.Sprintf("/call-logs/%.0f", row["id"])
	if row["total_tokens"] != float64(7) || row["ttft_ms"] != nil || row["upstream_http_status"] != float64(200) || row["duration_ms"] != result["metrics"].(obj)["duration_ms"] {
		t.Fatal("DB metrics")
	}
	call(alice, "GET", detail, nil)
	call(alice, "GET", "/admin"+detail, nil, 403)
	call(admin, "GET", detail, nil, 404)
	call(alice, "GET", "/call-logs?user_id=1", nil, 403)
	call(admin, "GET", "/admin"+detail, nil)
	if call(admin, "GET", fmt.Sprintf("/admin/call-logs?user_id=%d&request_id=%s", uid, row["request_id"]), nil).(obj)["total"] != float64(1) {
		t.Fatal("admin filter")
	}
	for _, bad := range []string{"status=other", "stream=yes", "model_id=0", "request_id=bad", "from=bad", "from=2025-01-01T00:00:00Z&to=2000-01-01T00:00:00Z"} {
		call(alice, "GET", "/call-logs?"+bad, nil, 400)
	}
	call(admin, "POST", "/chat", msg)
	call(alice, "GET", "/call-logs/2", nil, 404)
	msg["timeout_ms"] = 1
	call(alice, "POST", "/chat", msg, 504)
	delete(msg, "timeout_ms")
	if call(alice, "GET", "/call-logs?status=timeout", nil).(obj)["total"] != float64(1) {
		t.Fatal("timeout log")
	}
	end, stop := context.WithCancel(ctx)
	stop()
	now := time.Now().UTC()
	rec := calllog.Record{RequestID: strings.Repeat("f", 32), UserID: uint64(uid), ModelID: uint64(mid), ProviderID: uint64(pid), ModelCode: "mock-gpt", Status: "cancelled", HTTPStatus: 499, StartedAt: now, FinishedAt: now, Total: new(int)}
	records.Save(end, rec)
	records.Save(end, rec)
	cancelled := call(alice, "GET", "/call-logs?status=cancelled", nil).(obj)
	if cancelled["total"] != float64(1) || cancelled["items"].([]any)[0].(obj)["total_tokens"] != float64(0) || !strings.Contains(logs.String(), "call log insert failed") {
		t.Fatal("cancel cleanup or uniqueness")
	}
	if strings.Contains(logs.String(), prompt) || strings.Contains(logs.String(), result["content"].(string)) {
		t.Fatal("chat leaked")
	}

	m := obj{"provider_id": pid, "name": "Test", "code": "mock-gpt", "display_name": "custom", "enabled": false}
	call(admin, "PUT", mp, m)
	call(alice, "POST", "/chat", msg, 404)

	call(admin, "POST", syncPath, nil)
	item := call(admin, "GET", mp, nil).(obj)
	if item["display_name"] != "custom" || item["enabled"] != false {
		t.Fatal("sync overwrote changes")
	}
	visible(2)
	call(admin, "PATCH", mp+"/status", obj{"enabled": true})
	visible(3)
	call(admin, "PATCH", mp+"/status", obj{"enabled": false})
	visible(2)
	call(admin, "PATCH", path+"/status", obj{"enabled": false})
	visible(0)
	call(admin, "PATCH", mp+"/status", obj{"enabled": true})
	call(alice, "POST", "/chat", msg, 409)
	call(admin, "PATCH", mp+"/status", obj{"enabled": false})
	call(admin, "POST", syncPath, nil, 409)
	call(admin, "PATCH", path+"/status", obj{"enabled": true})
	visible(2)
	m["provider_id"] = 99999
	call(admin, "POST", models, m, 404)
	m["provider_id"] = pid
	m["code"] = "Mock-GPT"
	parallel(func() { call(admin, "POST", models, m, 200, 409) })
	call(admin, "POST", models, m, 409)
	p["name"] = "other"
	other := call(admin, "POST", providers, p).(obj)["id"].(float64)
	m["provider_id"] = other
	m["enabled"] = true
	otherModel := call(admin, "POST", models, m).(obj)["id"].(float64)
	call(alice, "POST", "/chat", obj{"model_id": otherModel, "messages": msg["messages"]}, 502)
	call(admin, "DELETE", fmt.Sprintf("%s/%.0f", models, otherModel), nil)
	failed := call(alice, "GET", fmt.Sprintf("/call-logs?status=failed&model_id=%.0f", otherModel), nil).(obj)
	if failed["total"] != float64(1) || failed["items"].([]any)[0].(obj)["upstream_http_status"] != float64(400) {
		t.Fatal("failed history after model deletion")
	}
	call(admin, "DELETE", fmt.Sprintf("%s/%.0f", providers, other), nil)
	p["name"] = "offline"
	p["base_url"] = "https://example.invalid"
	p["secret_ref"] = "TEST_REFERENCE"
	offline := call(admin, "POST", providers, p).(obj)["id"].(float64)
	call(admin, "POST", fmt.Sprintf("%s/%.0f/sync-models", providers, offline), nil, 403)
	m["provider_id"], m["enabled"] = offline, true
	unavailable := call(admin, "POST", models, m).(obj)["id"]
	call(alice, "POST", "/chat", obj{"model_id": unavailable, "messages": msg["messages"]}, 403)

	var before, after int64
	db.Model(&store.Model{}).Count(&before)
	// 外部失败使用已关闭的本地回环服务，不访问任何外部目标。
	closed := httptest.NewServer(gin.New())
	closed.Close()
	dead, e := catalog.New(repo, closed.URL, "")
	if e != nil {
		t.Fatal(e)
	}
	defer dead.Close()
	actor := store.Actor{ID: 1, Version: 1, RequestID: "fixture"}
	dp, e := dead.SaveProvider(ctx, actor, 0, &catalog.ProviderInput{Name: "dead", Protocol: "openai_compatible", URL: closed.URL, Timeout: 200, Enabled: true}, nil)
	if e != nil {
		t.Fatal("fixture provider")
	}
	if _, e = dead.Sync(ctx, actor, dp.ID); e == nil {
		t.Fatal("failed upstream accepted")
	}
	db.Model(&store.Model{}).Count(&after)
	if before != after {
		t.Error("unexpected model changes")
	}
	actor.RequestID = strings.Repeat("a", 100)
	if _, err := cat.SaveProvider(ctx, actor, 0, &catalog.ProviderInput{Name: "rollback", Protocol: "openai_compatible", URL: origin, Timeout: 100}, nil); err == nil {
		t.Fatal("expected audit error")
	}
	if db.Model(&store.Provider{}).Where("name=?", "rollback").Count(&n).Error != nil || n != 0 {
		t.Error("audit rollback failed")
	}
	t.Run("billing", func(t *testing.T) {
		call(alice, "GET", "/admin/audit-logs", nil, 403)
		call(alice, "PUT", "/admin/quotas/1", obj{}, 403)
		call(admin, "GET", "/dashboard", nil)
		call(admin, "GET", "/admin/bailian", nil)
		call(admin, "GET", "/admin/audit-logs", nil)
		if _, err := billing.Summary(ctx, 1); err != nil {
			t.Fatal(err)
		}
		call(admin, "GET", "/quota", nil)
		call(alice, "GET", "/quota", nil)
		pid := call(admin, "POST", providers, obj{"name": "isolated", "base_url": billing.Origin, "protocol": "openai_compatible", "enabled": true, "secret_ref": upstream.BailianKey, "timeout_ms": 1000}).(obj)["id"]
		mid := call(admin, "POST", models, obj{"provider_id": pid, "name": "isolated", "display_name": "isolated", "code": "qwen-max", "enabled": true}).(obj)["id"]
		input := obj{"model_id": mid, "messages": msg["messages"], "allow_external": true}
		call(alice, "POST", "/chat", input, 403)
		path := fmt.Sprintf("/admin/quotas/%d", uid)
		grant := obj{"model_id": mid, "provider_id": pid, "code": "qwen-max", "chat": true}
		policy := obj{"micros": 5000001, "tokens": 100000, "grants": []obj{grant}}
		call(admin, "PUT", path, policy, 400)
		t.Setenv("INSPECTOR_BUDGET_MICROS", "8000000")
		t.Setenv("INSPECTOR_BUDGET_TOKENS", "2000000")
		custom, err := budget.LoadLimits()
		if err != nil {
			t.Fatal(err)
		}
		billing.Limits = custom
		call(admin, "PUT", path, policy)
		if summary, err := billing.Summary(ctx, uint64(uid)); err != nil || summary.Limit.Micros != 8000000 || summary.Micros != 5000001 {
			t.Fatal("deployment budget", err)
		}
		billing.Limits = budget.Limits{}
		policy["micros"] = 80000
		call(admin, "PUT", path, policy)
		call(admin, "GET", path, nil)
		visible := call(alice, "GET", "/models", nil).([]any)
		found := false
		for _, item := range visible {
			dto := item.(obj)
			if dto["id"] == mid {
				found = dto["external"] == true && dto["can_chat"] == true && dto["can_inspect"] == nil
			}
		}
		if !found {
			t.Fatal("model grant missing")
		}
		input["allow_external"] = false
		call(alice, "POST", "/chat", input, 403)
		input["allow_external"] = true
		input["max_tokens"] = 65
		call(alice, "POST", "/chat", input, 400)
		route, err := cat.Resolve(ctx, uint64(mid.(float64)))
		if err != nil {
			t.Fatal(err)
		}
		reserve := func(id string, inspect bool) (func(upstream.Metrics), error) {
			return billing.Reserve(ctx, uint64(uid), route.Model, inspect, id, 64)
		}
		if _, err := reserve("task", true); err != a.Forbidden {
			t.Fatal("grant")
		}
		done, err := reserve("first", false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reserve("other", false); err != a.Limited {
			t.Fatal("slot")
		}
		prompt, completion, total := 10, 2, 12
		done(upstream.Metrics{Success: true, Usage: upstream.Usage{Prompt: &prompt, Completion: &completion, Total: &total}})
		done(upstream.Metrics{})
		if _, err := reserve("first", false); err == nil {
			t.Fatal("duplicate")
		}
		done, err = reserve("second", false)
		if err != nil {
			t.Fatal(err)
		}
		done(upstream.Metrics{})
		if _, err := reserve("third", false); err != budget.Exceeded {
			t.Fatal("over budget")
		}
		summary, err := billing.Summary(ctx, uint64(uid))
		if err != nil || summary.Used.Held != 74343 || summary.Used.Micros != 74387 || summary.Global.Count != 2 || summary.Used.Tokens != 30796 {
			t.Fatalf("unexpected totals %+v %v", summary.Used, err)
		}
		policy["grants"] = []obj{}
		call(admin, "PUT", path, policy)
		if _, err := reserve("after", false); err != a.Forbidden {
			t.Fatal("revoked")
		}
	})
	call(alice, "POST", "/auth/logout", nil)
	call(alice, "POST", "/chat", msg, 401)
	call(alice, "GET", "/auth/me", nil, 401)
	alice = login("alice", password)
	call(admin, "PUT", up, obj{"role": "admin"})
	call(alice, "GET", "/auth/me", nil, 401)
	alice = login("alice", password)
	var wg sync.WaitGroup
	wg.Go(func() { call(admin, "PUT", "/admin/users/1", obj{"role": "user"}, 200, 409) })
	wg.Go(func() { call(alice, "PUT", up, obj{"role": "user"}, 200, 409) })
	wg.Wait()
	if db.Model(&store.User{}).Where("role='admin' AND status='enabled'").Count(&n).Error != nil || n != 1 {
		t.Fatal("last admin lost")
	}
	for _, k := range []string{"user", "model", "provider"} {
		if db.Model(&store.AuditLog{}).Where("resource_type=? AND result='success'", k).Count(&n).Error != nil || n < 2 {
			t.Error("missing audit", k)
		}
	}
	for _, x := range []string{password, next, alice, admin, "TEST_REFERENCE", "password_hash", "$2a$"} {
		if strings.Contains(logs.String(), x) {
			t.Error("sensitive access log")
		}
	}
	rc.Close()
	call("", "POST", "/auth/login", account, 503)
}
