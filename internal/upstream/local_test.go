package upstream_test

import (
	"context"
	"os"
	"strings"
	"testing"

	u "go-llm-inspector/internal/upstream"
)

// 显式开启后只访问默认回环地址，不接受外部传入的目标。
func TestLocalMock(t *testing.T) {
	if os.Getenv("TEST_LOCAL_MOCK") != "1" {
		t.Skip("set TEST_LOCAL_MOCK=1 with the local mock on port 9090")
	}
	cfg := u.Config{}
	if os.Getenv("INSPECTOR_INTEGRATION") == "1" {
		cfg.BaseURL = "http://127.0.0.1:49090"
	}
	cl, err := u.NewMock(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.CloseIdleConnections()
	models, _, err := cl.Models(t.Context())
	if err != nil || len(models) != 3 {
		t.Fatal("model list", err)
	}
	for _, model := range models {
		req := request()
		req.Model = model.ID
		reply, chat, err := cl.Chat(t.Context(), req)
		if err != nil || !chat.Success || chat.TTFT != nil || chat.Total == nil || *chat.Total != 7 {
			t.Fatal("chat", err)
		}
		var result strings.Builder
		stream, err := cl.Stream(t.Context(), req, func(_ context.Context, part string) error {
			result.WriteString(part)
			return nil
		})
		if err != nil || !stream.Success || stream.TTFT == nil || stream.Total == nil || *stream.Total != 7 || result.String() != reply.Choices[0].Message.Content {
			t.Fatal("stream", err)
		}
		t.Logf("chat=%dms stream=%dms TTFT=%dms tokens=%d", chat.Duration, stream.Duration, *stream.TTFT, *stream.Total)
	}
}
