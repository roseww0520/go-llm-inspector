package web

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/cache"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/chat"
	"go-llm-inspector/internal/task"
	"go-llm-inspector/internal/user"
)

func Register(r *gin.Engine, l *slog.Logger, usersvc *user.Service, svc *catalog.Service, lim limiter, limits cache.Limits, logs *calllog.Service, tasks *task.Service) {
	_ = r.SetTrustedProxies(nil)
	r.RedirectTrailingSlash = false
	r.Use(requestID, access(l), recovery)
	r.NoRoute(func(c *gin.Context) { fail(c, a.Missing) })
	api := r.Group("/api/v1")
	api.POST("/auth/login", limit(lim, "login", limits.Login), login(usersvc, lim, limits.Login))
	signed := api.Group("", authenticate(usersvc))
	normal := signed.Group("", limit(lim, "user", limits.User))
	admins := signed.Group("/admin", admin, limit(lim, "admin", limits.Admin))
	users(normal, admins, usersvc)
	if svc.Billing != nil {
		governance(normal, admins, svc.Billing)
	}
	inspections(normal, admins, tasks)
	normal.POST("/chat", conversation(chat.New(svc, logs)))
	callLogs(normal, logs, false)
	callLogs(admins, logs, true)
	providers(admins, svc)
	routes(admins.Group("/models"), svc.Models, svc.Model, svc.SaveModel, svc.DeleteModel)
	normal.GET("/models", handle(func(c *gin.Context) (any, error) { return svc.Available(c.Request.Context(), current(c).ID) }))
	admins.POST("/providers/:id/sync-models", withID(func(c *gin.Context, n uint64) (any, error) { return svc.Sync(c.Request.Context(), actor(c), n) }))
}
