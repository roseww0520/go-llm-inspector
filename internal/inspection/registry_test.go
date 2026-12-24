package inspection

import "testing"

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if len(r.List("stream", "", nil)) != 4 || len(r.List("", "TTFT", nil)) != 1 {
		t.Fatal("filter")
	}
	if _, e := register([]Case{builtins[0], builtins[0]}); e == nil {
		t.Fatal("duplicate")
	}
	for _, v := range [][]string{nil, {"bad"}, {"ttft", "ttft"}} {
		if _, e := r.Plan(v); e == nil {
			t.Fatal("invalid plan")
		}
	}
	p, err := r.Plan([]string{"stream_basic", "usage_basic", "stream_done", "latency", "ttft"})
	if err != nil || len(p) != 2 || len(p[0].Cases) != 3 || len(p[1].Cases) != 2 {
		t.Fatal("grouping")
	}
}
