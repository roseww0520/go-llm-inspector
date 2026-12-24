package upstream_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go-llm-inspector/internal/mock"
	u "go-llm-inspector/internal/upstream"
)

func discard(context.Context, string) error { return nil }

func TestStreamCancellationWhileReading(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	cl := client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		_ = http.NewResponseController(w).Flush()
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("server never observed cancellation")
		}
	}), u.Config{StreamTimeout: 5 * time.Second})
	m, err := cl.Stream(ctx, request(), discard)
	checkError(t, m, err, u.Canceled)
	if m.TTFT != nil {
		t.Fatal("unexpected content")
	}
	<-stopped
}

func TestStream(t *testing.T) {
	var cl u.Client = client(t, mock.Handler(mock.Timing{}), u.Config{})
	var text strings.Builder
	m, err := cl.Stream(t.Context(), request(), func(_ context.Context, s string) error {
		if s == "" {
			t.Error("empty delta")
		}
		text.WriteString(s)
		return nil
	})
	if err != nil || !m.Success || text.String() != "你好，我是本地模型。" || m.TTFT == nil || *m.TTFT > m.Duration || *m.Prompt != 3 || *m.Completion != 4 || *m.Total != 7 {
		t.Fatal("invalid stream", err)
	}
}

func TestStreamFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    u.Kind
		partial bool
	}{
		{"missing_done", u.Interrupted, true}, {"disconnect", u.Interrupted, true}, {"broken_sse", u.InvalidJSON, false}, {"missing_choices", u.Protocol, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl := client(t, mock.Handler(mock.Timing{}), u.Config{Scenario: tc.name})
			m, err := cl.Stream(t.Context(), request(), discard)
			checkError(t, m, err, tc.kind)
			if (m.TTFT != nil) != tc.partial || m.Status != 200 {
				t.Fatal("partial metrics lost")
			}
			if tc.name == "missing_done" && m.Total == nil {
				t.Fatal("lost usage")
			}
		})
	}
}

func TestStreamCancellation(t *testing.T) {
	cl := client(t, mock.Handler(mock.Timing{Interval: time.Minute}), u.Config{StreamTimeout: 2 * time.Second})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m, err := cl.Stream(ctx, request(), func(context.Context, string) error { cancel(); return nil })
	checkError(t, m, err, u.Canceled)
	if m.TTFT == nil {
		t.Fatal("lost TTFT")
	}
	m, err = cl.Stream(t.Context(), request(), func(context.Context, string) error { return errors.New("private callback") })
	checkError(t, m, err, u.Interrupted)
}
