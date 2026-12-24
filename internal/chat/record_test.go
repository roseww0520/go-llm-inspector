package chat

import (
	"context"
	"errors"
	"fmt"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"testing"
	"time"
)

func TestRecord(t *testing.T) {
	for _, tc := range []struct {
		cause   error
		started bool
		status  string
		http    int
	}{
		{nil, false, "success", 200}, {fmt.Errorf("private: %w", context.DeadlineExceeded), false, "timeout", 504},
		{context.Canceled, false, "cancelled", 499}, {context.Canceled, true, "cancelled", 200},
		{errors.New("secret"), true, "failed", 200}, {errors.New("secret"), false, "failed", 502},
	} {
		m := upstream.Metrics{StartedAt: time.Now(), Duration: 123}
		m.Total = new(int)
		r := record(store.Actor{ID: 1}, store.Model{}, true, tc.started, m, tc.cause)
		if r.Status != tc.status || r.HTTPStatus != tc.http || r.UpstreamStatus != nil || r.TTFT != nil || r.Total == nil || *r.Total != 0 || r.Completion != nil || r.FinishedAt.Sub(r.StartedAt) != 123*time.Millisecond {
			t.Fatal("record")
		}
		if tc.cause != nil && (r.ErrorMessage == nil || *r.ErrorMessage == tc.cause.Error()) {
			t.Fatal("raw error")
		}
	}
}
