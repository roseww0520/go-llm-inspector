package web

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type counter map[string]int

func (m counter) Hit(_ context.Context, k string) (int, int, error) {
	if m == nil {
		return 0, 0, context.DeadlineExceeded
	}
	m[k]++
	return m[k], 5, nil
}

func TestProxy(t *testing.T) {
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.GET("/", limit(counter{}, "login", 1), func(c *gin.Context) { c.Status(200) })
	r.GET("/off", limit(counter(nil), "login", 1), func(c *gin.Context) { c.Status(200) })
	for i, tc := range []struct {
		path   string
		status int
	}{{"/", 200}, {"/", 429}, {"/off", 503}} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("X-Forwarded-For", []string{"127.0.0.1", "127.0.0.2", "127.0.0.3"}[i])
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status || w.Code == 429 && w.Header().Get("Retry-After") != "5" {
			t.Error(w.Code)
		}
	}
}
