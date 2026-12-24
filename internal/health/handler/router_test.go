package handler

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProbes(t *testing.T) {
	var failure error
	calls := 0
	r := Router(func(ctx context.Context) error {
		calls++
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 2*time.Second {
			t.Error("expected a deadline within two seconds")
		}
		return failure
	})
	check := func(path string, status int, body string) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || w.Body.String() != body {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	failure = errors.New("private details")
	check("/health", 200, `{"status":"ok"}`)
	check("/ready", 503, `{"status":"unavailable"}`)
	failure = nil
	check("/ready", 200, `{"status":"ok"}`)
	if calls != 2 {
		t.Fatal("unexpected database calls")
	}
}

func TestReadyPropagatesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := Router(func(probe context.Context) error {
		cancel()
		return probe.Err()
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/ready", nil).WithContext(ctx))
	if w.Code != 503 {
		t.Fatal("probe did not observe request cancellation")
	}
}
