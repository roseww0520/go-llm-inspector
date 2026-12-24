package web

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"

	a "go-llm-inspector/internal/apperror"
)

type limiter interface {
	Hit(context.Context, string) (int, int, error)
}

func limit(l limiter, group string, max int) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP()
		if group != "login" {
			key = strconv.FormatUint(current(c).ID, 10)
		}
		n, wait, err := l.Hit(c.Request.Context(), group+":"+key)
		if err != nil {
			fail(c, a.Unavailable)
			return
		}
		if n > max {
			c.Header("Retry-After", strconv.Itoa(wait))
			fail(c, a.Limited)
			return
		}
		c.Next()
	}
}
