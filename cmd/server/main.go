package main

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/cache"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/config"
	"go-llm-inspector/internal/database"
	"go-llm-inspector/internal/health/handler"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/task"
	"go-llm-inspector/internal/user"
	"go-llm-inspector/internal/web"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(c)
	if err != nil {
		return errors.New("database initialization failed")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("database pool unavailable")
	}
	defer pool.Close()
	gin.SetMode(gin.ReleaseMode)
	rc, err := cache.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tokens, err := auth.New(os.Getenv("JWT_SECRET"), os.Getenv("JWT_TTL"))
	if err != nil {
		return err
	}
	limits, err := cache.LoadLimits()
	if err != nil {
		return err
	}
	repo := store.New(db)
	svc, err := catalog.New(repo, os.Getenv("MOCK_ORIGIN"), os.Getenv("PROVIDER_TARGETS"))
	if err != nil {
		return err
	}
	defer svc.Close()
	key := ""
	if os.Getenv("INSPECTOR_ALLOW_EXTERNAL") == "true" {
		key = os.Getenv("BAILIAN_API_KEY")
	}
	caps, err := budget.LoadLimits()
	if err != nil {
		return err
	}
	if err := svc.ConfigureBilling(&budget.Service{DB: db, Redis: rc, Limits: caps}, os.Getenv("BAILIAN_WORKSPACE_ID"), key); err != nil {
		return err
	}
	r := handler.Router(cache.Ready(func(ctx context.Context) error { return database.Ping(ctx, db) }, rc))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	tc, err := task.Load()
	if err != nil {
		return err
	}
	tasks := task.New(db, tc, svc, logger)
	if err := tasks.StartScheduler(context.Background()); err != nil {
		return err
	}
	defer tasks.Stop()
	web.Register(r, logger, user.New(repo, tokens), svc, cache.NewLimiter(rc, limits.Window), limits, calllog.New(db, logger), tasks)
	host := os.Getenv("HTTP_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	s := http.Server{
		Addr:              host + ":" + c.Port,
		ErrorLog:          log.New(io.Discard, "", 0),
		Handler:           r,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      135 * time.Second, // 覆盖最长 120s 调用，SSE 另设每帧写期限。
		IdleTimeout:       60 * time.Second,
	}
	log.Print("listening on ", s.Addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		tasks.BeginShutdown()
		return s.Shutdown(shutdown)
	}
}
