package upstream_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-llm-inspector/internal/mock"
	u "go-llm-inspector/internal/upstream"
)

func client(t *testing.T, h http.Handler, c u.Config) *u.OpenAI {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c.BaseURL = s.URL
	cl, err := u.NewMock(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.CloseIdleConnections)
	return cl
}

func request() u.Request {
	return u.Request{Model: "mock-gpt", Messages: []u.Message{{Role: "user", Content: "private-input"}}}
}

func checkError(t *testing.T, m u.Metrics, err error, want u.Kind) {
	t.Helper()
	var e *u.Error
	if !errors.As(err, &e) || e.Kind != want || e.Status != m.Status || m.ErrorType != want || m.Success {
		t.Fatalf("want %s, got %v", want, err)
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("sensitive content in error")
	}
}

func TestConfig(t *testing.T) {
	for _, bad := range []string{"http://example.invalid:9090", "http://mock:9091", "https://127.0.0.1:9090", "http://user@127.0.0.1:9090", "http://127.0.0.1:9090/?private", "http://127.0.0.1:0"} {
		if _, err := u.NewMock(u.Config{BaseURL: bad}); err == nil {
			t.Fatal("unsafe target accepted")
		}
	}
	for _, cfg := range []u.Config{{Scenario: "arbitrary"}, {Timeout: -1}, {MaxEventBytes: -1}} {
		if _, err := u.NewMock(cfg); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
	for _, addr := range []string{"", "http://mock:9090", "http://[::1]:9090"} {
		cl, err := u.NewMock(u.Config{BaseURL: addr})
		if err != nil {
			t.Fatal(err)
		}
		cl.CloseIdleConnections()
	}
}

func TestChat(t *testing.T) {
	cl := client(t, mock.Handler(mock.Timing{}), u.Config{})
	models, m, err := cl.Models(t.Context())
	if err != nil || !m.Success || len(models) != 3 || models[1].ID != "mock-deepseek" {
		t.Fatal("models", err)
	}
	reply, m, err := cl.Chat(t.Context(), request())
	if err != nil || !m.Success || m.Status != 200 || m.TTFT != nil || m.StartedAt.IsZero() || *m.Total != 7 || reply.Choices[0].Message.Content != "你好，我是本地模型。" {
		t.Fatal("chat", err)
	}
	_, m, err = cl.Chat(t.Context(), u.Request{})
	checkError(t, m, err, u.Configuration)
}

func TestChatFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   u.Kind
		status int
	}{
		{"unauthorized", u.Unauthorized, 401}, {"rate_limit", u.RateLimit, 429}, {"server_error", u.Upstream, 500},
		{"invalid_json", u.InvalidJSON, 200}, {"missing_choices", u.Protocol, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl := client(t, mock.Handler(mock.Timing{}), u.Config{Scenario: tc.name})
			_, m, err := cl.Chat(t.Context(), request())
			checkError(t, m, err, tc.kind)
			if m.Status != tc.status {
				t.Fatal("status")
			}
		})
	}
}

func TestRedirectAndLimits(t *testing.T) {
	var redirects atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirects.Add(1) }))
	defer target.Close()
	cl := client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }), u.Config{})
	_, m, err := cl.Chat(t.Context(), request())
	checkError(t, m, err, u.Upstream)
	if redirects.Load() != 0 || m.Status != 307 {
		t.Fatal("redirect followed")
	}
	cl = client(t, mock.Handler(mock.Timing{}), u.Config{MaxBodyBytes: 16})
	_, m, err = cl.Chat(t.Context(), request())
	checkError(t, m, err, u.Protocol)
}

func TestChatCancellation(t *testing.T) {
	cl := client(t, mock.Handler(mock.Timing{Timeout: time.Minute}), u.Config{Scenario: "timeout", Timeout: 100 * time.Millisecond})
	_, m, err := cl.Chat(t.Context(), request())
	checkError(t, m, err, u.Timeout)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("deadline")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, m, err = cl.Chat(ctx, request())
	checkError(t, m, err, u.Canceled)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancel")
	}
}
