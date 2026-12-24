package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
)

type Input struct {
	External    bool               `json:"allow_external"`
	ModelID     uint64             `json:"model_id" binding:"required"`
	Messages    []upstream.Message `json:"messages" binding:"min=1,max=64"`
	Temperature *float64           `json:"temperature" binding:"omitempty,gte=0,lte=2"`
	MaxTokens   *int               `json:"max_tokens" binding:"omitempty,min=1,max=131072"`
	TimeoutMS   *int               `json:"timeout_ms" binding:"omitempty,min=1,max=120000"`
	Stream      bool               `json:"stream"`
}
type Timing struct {
	TTFT     *int64 `json:"ttft_ms"`
	Duration int64  `json:"duration_ms"`
}
type Result struct {
	Model   string         `json:"model"`
	Content string         `json:"content"`
	Finish  string         `json:"finish_reason"`
	Usage   upstream.Usage `json:"usage"`
	Metrics Timing         `json:"metrics"`
}
type Resolver interface {
	Resolve(context.Context, uint64) (catalog.Route, error)
}
type Recorder interface {
	Save(context.Context, calllog.Record)
}
type Service struct {
	routes Resolver
	logs   Recorder
}

func New(routes Resolver, logs Recorder) *Service { return &Service{routes, logs} }

func (s *Service) Run(ctx context.Context, actor store.Actor, in Input, emit upstream.OnContent) (Result, error) {
	for _, msg := range in.Messages {
		if (msg.Role != "user" && msg.Role != "assistant" && msg.Role != "system") || strings.TrimSpace(msg.Content) == "" {
			return Result{}, a.Bad("消息角色或文本无效")
		}
	}
	route, err := s.routes.Resolve(ctx, in.ModelID)
	if err != nil {
		return Result{}, err
	}
	model := route.Model
	if in.MaxTokens != nil && model.MaxOutputTokens > 0 && *in.MaxTokens > model.MaxOutputTokens {
		return Result{}, a.Bad("超过模型输出限制")
	}
	if in.Stream && (!model.SupportStream || emit == nil) {
		return Result{}, a.Bad("模型不支持流式调用")
	}
	timeout := route.Timeout
	if in.TimeoutMS != nil {
		timeout = min(timeout, time.Duration(*in.TimeoutMS)*time.Millisecond)
	}
	call, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req := upstream.Request{Model: model.Code, Messages: in.Messages, Temperature: in.Temperature, MaxTokens: in.MaxTokens}
	var m upstream.Metrics
	if route.Billing != nil {
		if !in.External {
			return Result{}, a.Forbidden
		}
		size := 0
		for _, msg := range in.Messages {
			size += len(msg.Content)
		}
		if size > 4096 || len(in.Messages) > 16 {
			return Result{}, a.Bad("真实调用限 16 条消息、正文合计 4096 字节")
		}
		limit := budget.MaxOutput
		if model.MaxOutputTokens > 0 {
			limit = min(limit, model.MaxOutputTokens)
		}
		if req.MaxTokens == nil {
			req.MaxTokens = &limit
		}
		if *req.MaxTokens > limit {
			return Result{}, a.Bad("真实调用输出限 64 Token")
		}
		settle, e := route.Billing.Reserve(call, actor.ID, model, false, "chat:"+actor.RequestID, *req.MaxTokens)
		if e != nil {
			return Result{}, e
		}
		defer func() { settle(m) }()
	}
	var reply upstream.Reply
	started := false
	if in.Stream {
		m, err = route.Client.Stream(call, req, func(ctx context.Context, text string) error {
			e := emit(ctx, text)
			if e == nil {
				started = true
			}
			return e
		})
	} else {
		reply, m, err = route.Client.Chat(call, req)
	}
	cancel()
	if !m.StartedAt.IsZero() {
		s.logs.Save(ctx, record(actor, model, in.Stream, started, m, err))
	}
	if err != nil {
		return Result{}, publicError(err)
	}
	if in.Stream {
		return Result{model.Code, "", m.FinishReason, m.Usage, Timing{m.TTFT, m.Duration}}, nil
	}
	choice := reply.Choices[0]
	return Result{model.Code, choice.Message.Content, choice.FinishReason, m.Usage, Timing{m.TTFT, m.Duration}}, nil
}

func publicError(err error) *a.Error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return a.Timeout
	case errors.Is(err, context.Canceled):
		return a.Cancelled
	default:
		return a.Upstream
	}
}
