package web

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/user"
)

type authenticator interface {
	Authenticate(context.Context, string) (user.View, uint64, error)
}

func authenticate(s authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		headers := c.Request.Header.Values("Authorization")
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(headers) != 1 || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 4096 {
			fail(c, a.Unauthorized)
			return
		}
		u, v, err := s.Authenticate(c.Request.Context(), parts[1])
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("user", u)
		c.Set("uid", u.ID)
		c.Set("version", v)
		c.Next()
	}
}

func current(c *gin.Context) user.View { return c.MustGet("user").(user.View) }

func actor(c *gin.Context) store.Actor {
	return store.Actor{ID: current(c).ID, Version: c.GetUint64("version"), RequestID: c.GetString("rid")}
}

func admin(c *gin.Context) {
	if current(c).Role != "admin" {
		fail(c, a.Forbidden)
		return
	}
	c.Next()
}

type loginInput struct {
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required"`
}

type passwordInput struct {
	Old string `json:"old_password" binding:"required"`
	New string `json:"new_password" binding:"required"`
}

type statusInput struct {
	Status string `json:"status" binding:"required,oneof=enabled disabled"`
}

type resetInput struct {
	Password string `json:"new_password" binding:"required"`
}

func withID(fn func(*gin.Context, uint64) (any, error)) gin.HandlerFunc {
	return handle(func(c *gin.Context) (any, error) {
		n, err := id(c)
		if err != nil {
			return nil, err
		}
		return fn(c, n)
	})
}

func login(s *user.Service, l limiter, max int) gin.HandlerFunc {
	return handle(func(c *gin.Context) (any, error) {
		in, e := body[loginInput](c)
		if e != nil {
			return nil, e
		}
		key := fmt.Sprintf("account:%x", sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(in.Username)))))
		n, wait, err := l.Hit(c.Request.Context(), key)
		if err != nil {
			return nil, a.Unavailable
		}
		if n > max {
			c.Header("Retry-After", strconv.Itoa(wait))
			return nil, a.Limited
		}
		return s.Login(c.Request.Context(), in.Username, in.Password)
	})
}

func users(normal, admins *gin.RouterGroup, s *user.Service) {
	normal.GET("/auth/me", handle(func(c *gin.Context) (any, error) { return current(c), nil }))
	normal.POST("/auth/logout", handle(func(c *gin.Context) (any, error) { return nil, s.Logout(c.Request.Context(), actor(c)) }))
	normal.PUT("/auth/password", handle(func(c *gin.Context) (any, error) {
		in, e := body[passwordInput](c)
		if e != nil {
			return nil, e
		}
		return nil, s.Change(c.Request.Context(), actor(c), in.Old, in.New)
	}))
	g := admins.Group("/users")
	g.GET("", handle(func(c *gin.Context) (any, error) {
		q, e := query(c)
		if e != nil {
			return nil, e
		}
		rows, n, e := s.List(c.Request.Context(), q)
		return page(q, rows, n), e
	}))
	g.POST("", handle(func(c *gin.Context) (any, error) {
		in, e := body[user.Create](c)
		if e != nil {
			return nil, e
		}
		return s.Create(c.Request.Context(), actor(c), in)
	}))
	g.GET("/:id", withID(func(c *gin.Context, n uint64) (any, error) { return s.Get(c.Request.Context(), n) }))
	g.PUT("/:id", withID(func(c *gin.Context, n uint64) (any, error) {
		in, e := body[user.Update](c)
		if e != nil {
			return nil, e
		}
		return s.Manage(c.Request.Context(), actor(c), n, &in, "")
	}))
	g.PATCH("/:id/status", withID(func(c *gin.Context, n uint64) (any, error) {
		in, e := body[statusInput](c)
		if e != nil {
			return nil, e
		}
		return s.Manage(c.Request.Context(), actor(c), n, nil, in.Status)
	}))
	g.POST("/:id/reset-password", withID(func(c *gin.Context, n uint64) (any, error) {
		in, e := body[resetInput](c)
		if e != nil {
			return nil, e
		}
		return nil, s.Reset(c.Request.Context(), actor(c), n, in.Password)
	}))
}
