package upstream

import (
	"context"
	"time"
)

// Client 可以并发复用。每次调用独立返回指标，包括失败时已收到的部分指标。
type Client interface {
	Models(context.Context) ([]Model, Metrics, error)
	Chat(context.Context, Request) (Reply, Metrics, error)
	Stream(context.Context, Request, OnContent) (Metrics, error)
	CloseIdleConnections()
}

// OnContent 同步接收非空文本。耗时操作应监听 ctx，返回错误会结束读取。
type OnContent func(context.Context, string) error

type Model struct {
	ID string `json:"id"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// 调用方只能传递聊天参数。协议模式、目标和请求头由客户端决定。
type Request struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
}

type Reply struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message      *Message `json:"message"`
		FinishReason string   `json:"finish_reason"`
	} `json:"choices"`
}

type Usage struct {
	Prompt     *int `json:"prompt_tokens"`
	Completion *int `json:"completion_tokens"`
	Total      *int `json:"total_tokens"`
}

type Metrics struct {
	Done, CleanEOF, DeltaSeen, BadDelta, AfterFinish, UsageEarly, InvalidUsage bool      `json:"-"`
	FinishReason                                                               string    `json:"finish_reason,omitempty"`
	StartedAt                                                                  time.Time `json:"started_at"`
	TTFT                                                                       *int64    `json:"ttft_ms"`
	Duration                                                                   int64     `json:"duration_ms"`
	Status                                                                     int       `json:"http_status"`
	Usage
	Success   bool `json:"success"`
	ErrorType Kind `json:"error_type,omitempty"`
}
