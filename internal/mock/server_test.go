package mock

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	for _, k := range []string{"MOCK_PORT", "MOCK_CONTAINER", "MOCK_INTERVAL", "MOCK_FIRST_DELAY", "MOCK_SLOW_DELAY", "MOCK_TIMEOUT_DELAY"} {
		t.Setenv(k, "")
	}
	if addr, timing, err := Load(); err != nil || addr != "127.0.0.1:9090" || timing.First != 100*time.Millisecond {
		t.Fatal("defaults")
	}
	t.Setenv("MOCK_CONTAINER", "1")
	t.Setenv("MOCK_PORT", "9100")
	t.Setenv("MOCK_INTERVAL", "2ms")
	if addr, timing, err := Load(); err != nil || addr != "0.0.0.0:9100" || timing.Interval != 2*time.Millisecond {
		t.Fatal("overrides")
	}
	t.Setenv("MOCK_INTERVAL", "-1ms")
	if _, _, err := Load(); err == nil {
		t.Fatal("negative interval")
	}
	t.Setenv("MOCK_PORT", "65536")
	if _, _, err := Load(); err == nil {
		t.Fatal("bad port")
	}
}

func TestRoutes(t *testing.T) {
	h := Handler(Timing{})
	for _, path := range []string{"/health", "/v1/models"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
			t.Error(path)
		}
	}
	const input = `{"model":"mock-qwen","messages":[{"role":"user","content":"private"}],"temperature":0,"max_tokens":1,`
	for _, tc := range []struct {
		scenario string
		stream   bool
		status   int
		want     string
	}{
		{"normal", false, 200, `"finish_reason":"length"`}, {"slow", true, 200, "data: [DONE]\n\n"},
		{"unauthorized", false, 401, "error"}, {"rate_limit", false, 429, "error"}, {"server_error", false, 500, "error"},
		{"timeout", false, 504, "error"}, {"unknown", false, 400, "error"}, {"broken_sse", false, 400, "error"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			body := input + `"stream":false}`
			if tc.stream {
				body = input + `"stream":true,"stream_options":{"include_usage":true}}`
			}
			r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			r.Header.Set("X-Mock-Scenario", tc.scenario)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), "private") {
				t.Fatal("unexpected response")
			}
			if tc.stream && (!w.Flushed || !strings.Contains(w.Body.String(), `"total_tokens":4`)) {
				t.Fatal("missing flush or usage")
			}
		})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("{}")))
	if w.Code != 400 {
		t.Fatal("invalid body accepted")
	}
}

func TestWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if wait(ctx, time.Hour) || !wait(context.Background(), time.Microsecond) {
		t.Fatal("timer cancellation")
	}
}
