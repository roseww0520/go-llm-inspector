package upstream

import (
	"context"
	"encoding/json"
	"io"
)

func (c *OpenAI) Models(ctx context.Context) ([]Model, Metrics, error) {
	var list struct {
		Data []Model `json:"data"`
	}
	m, err := c.do(ctx, "/v1/models", nil, false, func(_ context.Context, r io.Reader, _ *Metrics) error {
		if err := c.decode(r, &list); err != nil {
			return err
		}
		if list.Data == nil {
			return &Error{Kind: Protocol}
		}
		for _, v := range list.Data {
			if v.ID == "" {
				return &Error{Kind: Protocol}
			}
		}
		return nil
	})
	if err != nil {
		return nil, m, err
	}
	return list.Data, m, nil
}

func (c *OpenAI) chatBody(req Request, stream bool) ([]byte, error) {
	if req.Model == "" || len(req.Messages) == 0 {
		return nil, &Error{Kind: Configuration}
	}
	if c.bailian && BailianTemperature(req.Model) != nil {
		// 使用供应商默认值，旧版客户端传入的 0.7 也不会透传。
		req.Temperature = nil
	}
	payload := struct {
		Request
		Thinking *bool           `json:"enable_thinking,omitempty"`
		Stream   bool            `json:"stream"`
		Options  map[string]bool `json:"stream_options,omitempty"`
	}{Request: req, Stream: stream}
	if c.bailian && (req.Model == "qwen3.7-plus" || req.Model == "kimi-k3.1-pro") {
		payload.Thinking = new(bool)
	}
	if stream {
		payload.Options = map[string]bool{"include_usage": true}
	}
	return json.Marshal(payload)
}

func (u Usage) valid() bool {
	return (u.Prompt == nil || *u.Prompt >= 0) && (u.Completion == nil || *u.Completion >= 0) && (u.Total == nil || *u.Total >= 0)
}

const chatPath = "/v1/chat/completions"

func (c *OpenAI) Chat(ctx context.Context, req Request) (Reply, Metrics, error) {
	b, err := c.chatBody(req, false)
	if err != nil {
		return Reply{}, Metrics{ErrorType: Configuration}, &Error{Kind: Configuration}
	}
	var resp struct {
		Reply
		Usage Usage `json:"usage"`
	}
	m, err := c.do(ctx, chatPath, b, false, func(_ context.Context, r io.Reader, m *Metrics) error {
		if err := c.decode(r, &resp); err != nil {
			return err
		}
		if !resp.Usage.valid() {
			m.InvalidUsage = true
			return &Error{Kind: Protocol}
		}
		m.Usage = resp.Usage
		if len(resp.Choices) == 0 || resp.Choices[0].Message == nil {
			return &Error{Kind: Protocol}
		}
		return nil
	})
	if err != nil {
		return Reply{}, m, err
	}
	return resp.Reply, m, nil
}
