package chat

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/mock"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
)

type fixture struct {
	route catalog.Route
	rows  []calllog.Record
}

func (f *fixture) Resolve(context.Context, uint64) (catalog.Route, error) { return f.route, nil }
func (f *fixture) Save(_ context.Context, r calllog.Record)               { f.rows = append(f.rows, r) }

func TestRun(t *testing.T) {
	source := httptest.NewServer(mock.Handler(mock.Timing{First: 40 * time.Millisecond}))
	defer source.Close()
	for _, tc := range []struct {
		name, scenario string
		stream         bool
		want           string
	}{
		{"normal", "", false, "success"}, {"usage", "missing_usage", true, "success"},
		{"bad", "invalid_json", false, "failed"}, {"partial", "missing_done", true, "failed"},
		{"cancel", "", true, "cancelled"}, {"slow", "", false, "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, err := upstream.NewMock(upstream.Config{BaseURL: source.URL, Scenario: tc.scenario})
			if err != nil {
				t.Fatal(err)
			}
			defer cl.CloseIdleConnections()
			f := &fixture{route: catalog.Route{Model: store.Model{Base: store.Base{ID: 9}, ProviderID: 2, Code: "mock-gpt", SupportStream: true}, Client: cl, Timeout: time.Second}}
			s := New(f, f)
			in := Input{ModelID: 9, Stream: tc.stream, Messages: []upstream.Message{{Role: "user", Content: "sample"}}}
			if tc.name == "slow" {
				one := 1
				in.TimeoutMS = &one
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			result, err := s.Run(ctx, store.Actor{ID: 3, RequestID: "fixture"}, in, func(context.Context, string) error {
				if tc.name == "cancel" {
					cancel()
				}
				return nil
			})
			if (err == nil) != (tc.want == "success") || len(f.rows) != 1 {
				t.Fatal("result or record count")
			}
			r := f.rows[0]
			if r.Status != tc.want || r.UserID != 3 || r.ModelID != 9 || r.ProviderID != 2 || r.RequestID != "fixture" {
				t.Fatal("metadata")
			}
			if tc.stream && (r.TTFT == nil || r.HTTPStatus != 200) {
				t.Fatal("partial metrics")
			}
			if tc.name == "usage" && (r.Total != nil || result.Usage.Total != nil) {
				t.Fatal("missing usage")
			}
			if tc.name == "normal" && (result.Content == "" || r.Total == nil || *r.Total != 7) {
				t.Fatal("response")
			}
		})
	}
}
