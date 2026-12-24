package upstream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// readSSE 按空行派发事件。底层 HTTP Body 由请求的 context 负责中断阻塞读取。
func readSSE(ctx context.Context, r io.Reader, limit int, emit func(string) error) error {
	return scanSSE(ctx, r, limit, emit, &Metrics{})
}
func scanSSE(ctx context.Context, r io.Reader, limit int, emit func(string) error, m *Metrics) error {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, min(4096, limit+2)), limit+2)
	var data strings.Builder
	var size int
	var hasData bool
	for s.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := s.Text()
		if line == "" {
			size = 0
			if !hasData {
				continue
			}
			event := data.String()
			data.Reset()
			hasData = false
			if event == "[DONE]" {
				m.Done = true
				return nil
			}
			if err := emit(event); err != nil {
				return err
			}
			continue
		}
		// 同时限制单行和整帧，避免大量短行绕过单行长度限制。
		size += len(line) + 1
		if size > limit || !utf8.ValidString(line) {
			return &Error{Kind: Protocol}
		}
		field, value, _ := strings.Cut(line, ":")
		if field != "data" {
			continue
		}
		if hasData {
			data.WriteByte('\n')
		}
		hasData = true
		data.WriteString(strings.TrimPrefix(value, " "))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if errors.Is(s.Err(), bufio.ErrTooLong) {
		return &Error{Kind: Protocol}
	}
	m.CleanEOF = s.Err() == nil
	// 正常 EOF 也必须先见到 [DONE]。
	return &Error{Kind: Interrupted}
}

type chunk struct {
	Choices []struct {
		Delta        *Message `json:"delta"`
		FinishReason *string  `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
}

func (c *OpenAI) Stream(ctx context.Context, req Request, onContent OnContent) (Metrics, error) {
	b, err := c.chatBody(req, true)
	if err != nil || onContent == nil {
		return Metrics{ErrorType: Configuration}, &Error{Kind: Configuration}
	}
	return c.do(ctx, chatPath, b, true, func(ctx context.Context, r io.Reader, m *Metrics) error {
		var seen bool
		limited := &io.LimitedReader{R: r, N: int64(c.cfg.MaxBodyBytes) + 1}
		err := scanSSE(ctx, limited, c.cfg.MaxEventBytes, func(data string) error {
			var part chunk
			if err := json.Unmarshal([]byte(data), &part); err != nil {
				if !json.Valid([]byte(data)) {
					return &Error{Kind: InvalidJSON}
				}
				return &Error{Kind: Protocol}
			}
			if part.Usage != nil {
				if !part.Usage.valid() {
					m.InvalidUsage = true
					return &Error{Kind: Protocol}
				}
				if m.FinishReason == "" && (len(part.Choices) == 0 || part.Choices[0].FinishReason == nil) {
					m.UsageEarly = true
				}
				m.Usage = *part.Usage
			}
			if len(part.Choices) == 0 {
				if part.Choices != nil && part.Usage != nil {
					return nil
				}
				return &Error{Kind: Protocol}
			}
			choice := part.Choices[0]
			if choice.Delta != nil {
				m.DeltaSeen = true
			}
			if choice.Delta == nil && choice.FinishReason == nil {
				m.BadDelta = true
				return &Error{Kind: Protocol}
			}
			if m.FinishReason != "" && (choice.FinishReason != nil || choice.Delta != nil && choice.Delta.Content != "") {
				m.AfterFinish = true
			}
			seen = true
			if choice.FinishReason != nil {
				m.FinishReason = *choice.FinishReason
			}
			if choice.Delta == nil || choice.Delta.Content == "" {
				return nil
			}
			m.firstContent()
			if err := onContent(ctx, choice.Delta.Content); err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				return &Error{Kind: Interrupted}
			}
			return ctx.Err()
		}, m)
		if limited.N == 0 || err == nil && !seen {
			return &Error{Kind: Protocol}
		}
		return err
	})
}
