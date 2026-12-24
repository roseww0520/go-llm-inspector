package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

func Router(ping func(context.Context) error) *gin.Engine {
	r := gin.New()
	ok := func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) }
	r.GET("/health", ok)
	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if ping(ctx) != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		ok(c)
	})
	return r
}
