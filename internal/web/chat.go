package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/chat"
)

func conversation(s *chat.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		in, err := body[chat.Input](c)
		if err != nil {
			fail(c, err)
			return
		}
		out := events{c.Writer}
		result, err := s.Run(c.Request.Context(), actor(c), in, out.message)
		if err != nil {
			if !c.Writer.Written() {
				fail(c, err)
				return
			}
			// 首帧已发出，HTTP 状态不可更改。
			e := a.Public(err)
			c.Set("code", e.Code)
			_ = out.send("error", gin.H{"code": e.Code, "message": e.Message, "request_id": c.GetString("rid")})
			return
		}
		if !in.Stream {
			c.JSON(200, gin.H{"code": 0, "message": "success", "request_id": c.GetString("rid"), "data": result})
			return
		}
		if out.send("finish", gin.H{"finish_reason": result.Finish}) != nil || out.send("usage", result.Usage) != nil || out.send("metrics", result.Metrics) != nil {
			return
		}
		_ = out.send("", nil)
	}
}

type events struct{ w gin.ResponseWriter }

func (e events) message(ctx context.Context, part string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.send("message", gin.H{"content": part}) != nil {
		return context.Canceled
	}
	return nil
}

// 单个请求 goroutine 顺序写入，只有第一帧真正到来才提交 SSE 响应头。
func (e events) send(name string, v any) error {
	if !e.w.Written() {
		h := e.w.Header()
		h.Set("Content-Type", "text/event-stream; charset=utf-8")
		h.Set("Cache-Control", "no-cache, no-store")
		h.Set("X-Accel-Buffering", "no")
	}
	// Gin 的 Flush 不返回错误，底层 net/http 支持 FlushError。
	var writer http.ResponseWriter = e.w
	if u, ok := writer.(interface{ Unwrap() http.ResponseWriter }); ok {
		writer = u.Unwrap()
	}
	rc := http.NewResponseController(writer)
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
	frame := "data: [DONE]\n\n"
	if name != "" {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		frame = fmt.Sprintf("event: %s\ndata: %s\n\n", name, b)
	}
	if _, err := e.w.WriteString(frame); err != nil {
		return err
	}
	return rc.Flush()
}
