package upstream

import (
	"context"
	"errors"
	"fmt"
	"net"
)

type Kind string

const (
	Configuration Kind = "configuration_error"
	Network       Kind = "network_error"
	Timeout       Kind = "timeout_error"
	Canceled      Kind = "canceled_error"
	Unauthorized  Kind = "unauthorized_error"
	RateLimit     Kind = "rate_limit_error"
	Upstream      Kind = "upstream_error"
	InvalidJSON   Kind = "invalid_json_error"
	Protocol      Kind = "protocol_error"
	Interrupted   Kind = "stream_interrupted_error"
)

type Error struct {
	Kind   Kind
	Status int
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return string(e.Kind)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Kind, e.Status)
}

func (e *Error) Is(target error) bool {
	return (e.Kind == Canceled && target == context.Canceled) || (e.Kind == Timeout && target == context.DeadlineExceeded)
}

// 仅暴露分类与状态码，避免把 URL、原始响应或调用方错误带进日志。
func classify(ctx context.Context, err error) Kind {
	var ne net.Error
	var typed *Error
	switch {
	case errors.Is(context.Cause(ctx), context.DeadlineExceeded):
		return Timeout
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		return Canceled
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return Timeout
	case errors.As(err, &typed):
		return typed.Kind
	default:
		return Network
	}
}

func statusKind(status int) Kind {
	switch status {
	case 401, 403:
		return Unauthorized
	case 429:
		return RateLimit
	default:
		return Upstream
	}
}
