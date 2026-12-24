package inspection

import (
	"context"
	"go-llm-inspector/internal/upstream"
)

// Observation 不保留模型消息和原始报文。
type Observation struct {
	upstream.Metrics
	Listed, Text bool
}

func Execute(ctx context.Context, client upstream.Client, kind, model string, limit int) Observation {
	var o Observation
	req := upstream.Request{Model: model, MaxTokens: &limit, Messages: []upstream.Message{{Role: "user", Content: "Reply OK."}}}
	switch kind {
	case "models":
		list, m, _ := client.Models(ctx)
		o.Metrics = m
		for _, item := range list {
			if item.ID == model {
				o.Listed = true
				break
			}
		}
	case "stream":
		o.Metrics, _ = client.Stream(ctx, req, func(ctx context.Context, _ string) error { o.Text = true; return ctx.Err() })
	case "chat", "params", "multi":
		if kind == "multi" {
			req.Messages = []upstream.Message{
				{Role: "system", Content: "Be brief."}, {Role: "user", Content: "Say OK."}, {Role: "assistant", Content: "OK"}, {Role: "user", Content: "Repeat."},
			}
		}
		if kind == "params" {
			req.Temperature = new(float64)
		}
		reply, m, _ := client.Chat(ctx, req)
		o.Metrics = m
		if len(reply.Choices) > 0 && reply.Choices[0].Message != nil {
			o.Text = reply.Choices[0].Message.Content != ""
			o.FinishReason = reply.Choices[0].FinishReason
		}
	default:
		o.ErrorType = upstream.Configuration
	}
	return o
}
