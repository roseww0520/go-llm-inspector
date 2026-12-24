package task

import (
	"context"
	"go-llm-inspector/internal/catalog"
	"testing"
)

type external struct{}

func (external) Resolve(context.Context, uint64) (catalog.Route, error) { return catalog.Route{}, nil }
func TestExternalOptIn(t *testing.T) {
	s := Service{catalog: external{}}
	for _, enable := range []bool{true, false} {
		for _, confirm := range []bool{true, false} {
			s.cfg.External = enable
			_, err := s.routes(t.Context(), Input{Models: []uint64{1}, External: confirm})
			if (err == nil) != (enable && confirm) {
				t.Fatal("unsafe external opt-in")
			}
		}
	}
}
