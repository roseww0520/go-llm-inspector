package task

import (
	"context"
	"go-llm-inspector/internal/inspection"
	"testing"
	"time"
)

func TestTerminal(t *testing.T) {
	for _, tc := range []struct {
		state, failure string
		stop           bool
		err            error
		want           string
	}{
		{"running", "", false, nil, "completed"}, {"running", "DB", false, nil, "failed"}, {"running", "", true, context.Canceled, "interrupted"},
		{"running", "", false, context.DeadlineExceeded, "failed"}, {"cancelling", "", false, nil, "cancelled"}, {"cancelling", "", true, context.Canceled, "cancelled"},
	} {
		if got, _ := terminal(tc.state, tc.failure, tc.stop, tc.err); got != tc.want {
			t.Fatal(got)
		}
	}
}
func TestPlanLimits(t *testing.T) {
	s := Service{registry: inspection.NewRegistry(), cfg: Config{Models: 3, Cases: 10, Global: 3, MaxRequests: 9, TaskTimeout: time.Minute, CaseTimeout: time.Second}}
	in := Input{Name: "test", Models: []uint64{1, 2, 3}, Cases: []string{"model_available", "chat_basic", "chat_multi_turn", "stream_basic", "stream_delta", "stream_done", "usage_basic", "usage_stream", "ttft", "latency"}, Concurrency: 3}
	p, e := s.plan(in)
	if e != nil || p.Requests != 9 || p.Assertions != 30 {
		t.Fatal(p, e)
	}
	for _, f := range []func(*Input){
		func(i *Input) { i.Models = []uint64{1, 1} }, func(i *Input) { i.Models = nil }, func(i *Input) { i.Models = []uint64{0} }, func(i *Input) { i.Cases = nil }, func(i *Input) { i.Concurrency = 4 }, func(i *Input) { i.Timeout = new(int) }, func(i *Input) { i.Budget = new(int) }, func(i *Input) { i.Cases = []string{"models_list", "chat_basic", "stream_basic", "chat_multi_turn"} },
	} {
		v := in
		f(&v)
		if _, e := s.plan(v); e == nil {
			t.Error("limit ignored")
		}
	}
}
