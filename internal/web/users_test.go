package web

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"go-llm-inspector/internal/user"
)

type stub string

func (s stub) Authenticate(context.Context, string) (user.View, uint64, error) {
	return user.View{ID: 3, Role: string(s)}, 2, nil
}

func TestAuth(t *testing.T) {
	for _, tc := range []struct {
		role, h string
		want    int
	}{{"admin", "", 401}, {"admin", "Bad format", 401}, {"user", "Bearer test", 403}, {"admin", "Bearer test", 200}} {
		r := gin.New()
		r.GET("/", authenticate(stub(tc.role)), admin, handle(func(c *gin.Context) (any, error) { return actor(c).ID, nil }))
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", tc.h)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Error(w.Code)
		}
	}
}
