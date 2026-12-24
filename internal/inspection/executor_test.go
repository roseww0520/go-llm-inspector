package inspection

import (
	"go-llm-inspector/internal/mock"
	u "go-llm-inspector/internal/upstream"
	"net/http/httptest"
	"testing"
	"time"
)

func TestObservation(t *testing.T) {
	server := httptest.NewServer(mock.Handler(mock.Timing{Slow: 20 * time.Millisecond, Timeout: time.Second}))
	defer server.Close()
	for _, c := range builtins {
		cl, _ := u.NewMock(u.Config{BaseURL: server.URL})
		o := Execute(t.Context(), cl, c.Kind, "mock-gpt", 32)
		cl.CloseIdleConnections()
		if v := Validate(c.Code, o, 5000); v.Status != "passed" {
			t.Fatal(c.Code, v)
		}
	}
	for _, tc := range []struct{ scenario, kind, code, want string }{
		{"missing_usage", "stream", "usage_stream", "warning"}, {"missing_usage", "chat", "usage_basic", "warning"},
		{"invalid_json", "chat", "chat_basic", "failed"}, {"missing_choices", "chat", "chat_basic", "failed"},
		{"broken_sse", "stream", "stream_delta", "failed"}, {"missing_done", "stream", "stream_done", "failed"},
		{"disconnect", "stream", "stream_done", "error"}, {"slow", "chat", "latency", "warning"}, {"timeout", "chat", "chat_basic", "error"},
		{"unauthorized", "chat", "chat_basic", "error"}, {"rate_limit", "stream", "stream_basic", "error"}, {"server_error", "chat", "chat_basic", "error"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			timeout := time.Second
			if tc.scenario == "timeout" {
				timeout = 30 * time.Millisecond
			}
			cl, err := u.NewMock(u.Config{BaseURL: server.URL, Scenario: tc.scenario, Timeout: timeout})
			if err != nil {
				t.Fatal(err)
			}
			defer cl.CloseIdleConnections()
			o := Execute(t.Context(), cl, tc.kind, "mock-gpt", 32)
			v := Validate(tc.code, o, 1)
			if v.Status != tc.want {
				t.Fatal(v)
			}
		})
	}
}
func TestEvidence(t *testing.T) {
	o := Observation{Metrics: u.Metrics{Success: true, Usage: u.Usage{Prompt: new(int)}}}
	if Validate("usage_basic", o, 10).Status != "warning" {
		t.Fatal("partial usage")
	}
	n := 1
	o.Total = &n
	o.Completion = new(int)
	if Validate("usage_stream", o, 10).Status != "failed" {
		t.Fatal("sum")
	}
	o.Prompt = &n
	if Validate("usage_stream", o, 10).Status != "passed" {
		t.Fatal("zero")
	}
	o.UsageEarly = true
	if Validate("usage_stream", o, 10).Status != "failed" {
		t.Fatal("ordering")
	}
	o.AfterFinish = true
	if Validate("stream_finish_reason", o, 10).Status != "failed" {
		t.Fatal("after finish")
	}
}
