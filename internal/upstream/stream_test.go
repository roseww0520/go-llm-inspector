package upstream

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSSEFraming(t *testing.T) {
	wire := ": heartbeat\r\n\r\nid: 1\r\ndata: {\r\ndata: \"text\":\"中文\"}\r\n\r\n\ndata:second\n\ndata: [DONE]\n\ndata: ignored\n\n"
	var events []string
	err := readSSE(t.Context(), iotest.OneByteReader(strings.NewReader(wire)), 128, func(s string) error {
		events = append(events, s)
		return nil
	})
	if err != nil || len(events) != 2 || events[0] != "{\n\"text\":\"中文\"}" || events[1] != "second" {
		t.Fatal("invalid framing", err)
	}
}

func TestSSEBounds(t *testing.T) {
	for _, tc := range []struct {
		name, wire string
		want       Kind
	}{
		{"long line", strings.Repeat("a", 100), Protocol},
		{"short lines", strings.Repeat("data: a\n", 10) + "\n", Protocol},
		{"eof", "data: a\n\n", Interrupted},
		{"incomplete", "data: [DONE]\n", Interrupted},
		{"utf8", "data: \xff\n\n", Protocol},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := readSSE(t.Context(), strings.NewReader(tc.wire), 32, func(string) error { return nil })
			var e *Error
			if !errors.As(err, &e) || e.Kind != tc.want {
				t.Fatal(err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(readSSE(ctx, strings.NewReader("data: x\n\n"), 32, nil), context.Canceled) {
		t.Fatal("ignored cancel")
	}
}
