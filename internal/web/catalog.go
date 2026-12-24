package web

import (
	"context"

	"github.com/gin-gonic/gin"

	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/store"
)

type enabledInput struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

// 两类管理资源只共享 HTTP 参数绑定。业务约束由各自的 service 方法负责。
func routes[I, V any](g *gin.RouterGroup,
	list func(context.Context, store.Query) ([]V, int64, error),
	get func(context.Context, uint64) (V, error),
	save func(context.Context, store.Actor, uint64, *I, *bool) (V, error),
	remove func(context.Context, store.Actor, uint64) error) {
	g.GET("", handle(func(c *gin.Context) (any, error) {
		q, e := query(c)
		if e != nil {
			return nil, e
		}
		items, n, e := list(c.Request.Context(), q)
		return page(q, items, n), e
	}))
	g.GET("/:id", withID(func(c *gin.Context, n uint64) (any, error) { return get(c.Request.Context(), n) }))
	write := func(c *gin.Context, n uint64) (any, error) {
		in, e := body[I](c)
		if e != nil {
			return nil, e
		}
		return save(c.Request.Context(), actor(c), n, &in, nil)
	}
	g.POST("", handle(func(c *gin.Context) (any, error) { return write(c, 0) }))
	g.PUT("/:id", withID(write))
	g.PATCH("/:id/status", withID(func(c *gin.Context, n uint64) (any, error) {
		in, e := body[enabledInput](c)
		if e != nil {
			return nil, e
		}
		return save(c.Request.Context(), actor(c), n, nil, in.Enabled)
	}))
	g.DELETE("/:id", withID(func(c *gin.Context, n uint64) (any, error) {
		return nil, remove(c.Request.Context(), actor(c), n)
	}))
}

func providers(admins *gin.RouterGroup, s *catalog.Service) {
	routes(admins.Group("/providers"), s.Providers, s.Provider, s.SaveProvider, s.DeleteProvider)
}
