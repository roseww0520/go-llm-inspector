package upstream_test

import (
	"fmt"
	"go-llm-inspector/internal/mock"
	u "go-llm-inspector/internal/upstream"
	"net/http"
	"testing"
	"time"
)

func TestIdleAndTotalLimits(t *testing.T) {
	cl := client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": ping\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			t.Error("idle stream leaked")
		}
	}), u.Config{IdleTimeout: 80 * time.Millisecond})
	m, err := cl.Stream(t.Context(), request(), discard)
	checkError(t, m, err, u.Timeout)
	if m.Status != 200 || m.TTFT != nil {
		t.Fatal("partial metrics")
	}
	cl = client(t, mock.Handler(mock.Timing{}), u.Config{MaxBodyBytes: 300})
	m, err = cl.Stream(t.Context(), request(), discard)
	checkError(t, m, err, u.Protocol)
}
