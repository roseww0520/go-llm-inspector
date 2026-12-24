package web

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/store"
)

func requestID(c *gin.Context) {
	var b [16]byte
	rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	c.Set("rid", id)
	c.Header("X-Request-ID", id)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Next()
}

func access(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		l.Info("access", "request_id", c.GetString("rid"), "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds(), "user_id", c.GetUint64("uid"), "error_code", c.GetInt("code"))
	}
}

func recovery(c *gin.Context) {
	defer func() {
		if recover() != nil {
			c.Abort()
			if !c.Writer.Written() {
				fail(c, a.Internal)
			}
		}
	}()
	c.Next()
}

func fail(c *gin.Context, err error) {
	e := a.Public(err)
	c.Set("code", e.Code)
	c.AbortWithStatusJSON(e.Status, gin.H{"code": e.Code, "message": e.Message, "request_id": c.GetString("rid")})
}

type endpoint func(*gin.Context) (any, error)

func handle(fn endpoint) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, err := fn(c)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"code": 0, "message": "success", "data": v, "request_id": c.GetString("rid")})
	}
}

func body[T any](c *gin.Context) (T, error) {
	var v T
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		return v, a.Bad("请检查 JSON 格式、字段及大小")
	}
	if err := binding.Validator.ValidateStruct(&v); err != nil {
		var fields validator.ValidationErrors
		if errors.As(err, &fields) {
			return v, a.Bad("请检查字段 " + fields[0].Field())
		}
		return v, a.Bad("参数不合法")
	}
	return v, nil
}

func id(c *gin.Context) (uint64, error) {
	v, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || v == 0 {
		return 0, a.Bad("无效 ID")
	}
	return v, nil
}

func query(c *gin.Context) (store.Query, error) {
	var q store.Query
	p, e := strconv.Atoi(c.DefaultQuery("page", "1"))
	s, e2 := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if e != nil || e2 != nil || p < 1 || p > 1000000 || s < 1 || s > 100 {
		return q, a.Bad("分页参数不合法")
	}
	q.Page, q.Size, q.Search = p, s, c.Query("q")
	if len(q.Search) > 512 {
		return q, a.Bad("搜索内容过长")
	}
	if v, ok := c.GetQuery("enabled"); ok {
		if v != "true" && v != "false" {
			return q, a.Bad("enabled 应为布尔值")
		}
		b := v == "true"
		q.Enabled = &b
	}
	if v, ok := c.GetQuery("provider_id"); ok {
		q.ProviderID, e = strconv.ParseUint(v, 10, 64)
		if e != nil || q.ProviderID == 0 {
			return q, a.Bad("provider_id 不合法")
		}
	}
	return q, nil
}

func page(q store.Query, items any, n int64) any {
	return gin.H{"items": items, "total": n, "page": q.Page, "page_size": q.Size}
}
