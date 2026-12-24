package upstream_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go-llm-inspector/internal/mock"
	u "go-llm-inspector/internal/upstream"
)

func TestUsage(t *testing.T) {
	cl := client(t, mock.Handler(mock.Timing{}), u.Config{Scenario: "missing_usage"})
	_, m, err := cl.Chat(t.Context(), request())
	if err != nil || m.Usage != (u.Usage{}) {
		t.Fatal("unknown chat usage")
	}
	m, err = cl.Stream(t.Context(), request(), discard)
	if err != nil || m.Usage != (u.Usage{}) {
		t.Fatal("unknown stream usage")
	}
	cl = client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Mock-Scenario") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected header")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`)
	}), u.Config{})
	_, m, err = cl.Chat(t.Context(), request())
	if err != nil || m.Total == nil || *m.Total != 0 || m.Prompt == nil || m.Completion == nil {
		t.Fatal("lost zero")
	}
}

func TestFirstContent(t *testing.T) {
	// 只比较事件顺序和宽松下界，避免依赖具体的系统调度耗时。
	cl := client(t, mock.Handler(mock.Timing{Slow: 30 * time.Millisecond}), u.Config{Scenario: "slow"})
	var first time.Time
	m, err := cl.Stream(t.Context(), request(), func(context.Context, string) error {
		if first.IsZero() {
			first = time.Now()
		}
		return nil
	})
	if err != nil || m.TTFT == nil || *m.TTFT < 20 || *m.TTFT > first.Sub(m.StartedAt).Milliseconds() {
		t.Fatal("wrong first content timestamp", err)
	}
}

func TestTimeouts(t *testing.T) {
	h := mock.Handler(mock.Timing{Timeout: time.Minute, First: time.Minute})
	cl := client(t, h, u.Config{Scenario: "timeout", HeaderTimeout: 100 * time.Millisecond})
	_, m, err := cl.Chat(t.Context(), request())
	checkError(t, m, err, u.Timeout)
	cl = client(t, h, u.Config{StreamTimeout: 300 * time.Millisecond})
	m, err = cl.Stream(t.Context(), request(), discard)
	checkError(t, m, err, u.Timeout)
	if m.Status != 200 || m.TTFT != nil {
		t.Fatal("role should not set TTFT")
	}
}

func TestNetworkAndProtocol(t *testing.T) {
	s := httptest.NewServer(mock.Handler(mock.Timing{}))
	s.Close()
	cl, err := u.NewMock(u.Config{BaseURL: s.URL, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer cl.CloseIdleConnections()
	_, m, err := cl.Models(t.Context())
	checkError(t, m, err, u.Network)
	for _, tc := range []struct {
		media, body string
		want        u.Kind
	}{
		{"application/json", `{"data":[{}]}`, u.Protocol},
		{"application/json", `{"data":"private"}`, u.Protocol},
		{"text/plain", "private response", u.Protocol},
		{"application/json", "{private", u.InvalidJSON},
	} {
		cl := client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", tc.media)
			fmt.Fprint(w, tc.body)
		}), u.Config{})
		_, m, err := cl.Models(t.Context())
		checkError(t, m, err, tc.want)
	}
}

func TestConcurrentIsolation(t *testing.T) {
	cl := client(t, mock.Handler(mock.Timing{}), u.Config{})
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			n := 1 + i%4
			req := request()
			req.MaxTokens = &n
			req.Model = []string{"mock-gpt", "mock-qwen", "mock-deepseek"}[i%3]
			count := 0
			m, err := cl.Stream(t.Context(), req, func(context.Context, string) error { count++; return nil })
			if err != nil || count != n || m.Completion == nil || *m.Completion != n {
				t.Error("stream isolation", i, err)
			}
			result, m, err := cl.Chat(t.Context(), req)
			if err != nil || result.Model != req.Model || m.Total == nil || *m.Total != 3+n || m.TTFT != nil {
				t.Error("chat isolation", i, err)
			}
		})
	}
	wg.Wait()
}
