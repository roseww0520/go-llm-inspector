package budget

import (
	"go-llm-inspector/internal/upstream"
	"testing"
)

func TestPriceAndLimits(t *testing.T) {
	for code, want := range map[string]int64{"qwen-max": 74343, "qwen3.7-plus": 61952, "kimi-k3.1-pro": 403712} {
		if !Supported(code) || prices[code].cost(maxPrompt, 64) != want {
			t.Fatal(code)
		}
	}
	if Supported("") || Supported("Qwen-Max") || Supported("unpriced") {
		t.Fatal("unknown model")
	}
	q := Quota{Micros: 100, Tokens: 200}
	c := Charge{Micros: 50, Tokens: 100}
	for _, tc := range []struct {
		used Usage
		ok   bool
	}{
		{Usage{Micros: 50, Tokens: 100}, true}, {Usage{Micros: 51}, false}, {Usage{Tokens: 101}, false}, {Usage{Micros: 101}, false},
	} {
		if fits(q, tc.used, c) != tc.ok {
			t.Error("bounds")
		}
	}
}
func TestTrustedUsage(t *testing.T) {
	for _, tc := range []struct {
		in, out, total int
		ok             bool
	}{
		{1, 0, 1, true}, {30720, 64, 30784, true}, {30721, 1, 30722, false}, {1, 65, 66, false}, {1, -1, 0, false}, {1, 2, 2, false}, {0, 1, 1, false},
	} {
		m := upstream.Metrics{Success: true, Usage: upstream.Usage{Prompt: &tc.in, Completion: &tc.out, Total: &tc.total}}
		if reliable(m, 64) != tc.ok {
			t.Errorf("usage %v", tc)
		}
		m.UsageEarly = true
		if reliable(m, 64) {
			t.Fatal("early usage")
		}
	}
	if reliable(upstream.Metrics{Success: true}, 64) {
		t.Fatal("missing usage")
	}
}
