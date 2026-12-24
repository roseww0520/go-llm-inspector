package web

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSafeLogs(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	var b bytes.Buffer
	r := gin.New()
	r.Use(requestID, access(slog.New(slog.NewJSONHandler(&b, nil))), recovery)
	r.POST("/test/:id", handle(func(c *gin.Context) (any, error) {
		if c.Query("panic") != "" {
			panic("private")
		}
		return nil, errors.New("private")
	}))
	for _, v := range []string{"", "1"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/test/private?password=private&panic="+v, strings.NewReader("private"))
		req.Header.Set("Authorization", "Bearer private")
		req.Header.Set("Cookie", "private")
		r.ServeHTTP(w, req)
		if w.Code != 500 || strings.Contains(b.String()+w.Body.String(), "private") || w.Header().Get("X-Request-ID") == "" {
			t.Fatal("unsafe error handling")
		}
	}
	if !strings.Contains(b.String(), "/test/:id") {
		t.Fatal("missing route template")
	}
}
