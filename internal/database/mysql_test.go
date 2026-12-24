package database

import (
	"context"
	"errors"
	"testing"

	"go-llm-inspector/internal/config"
)

func TestCancelledPing(t *testing.T) {
	db, err := Open(config.Config{Host: "127.0.0.1", DBPort: "3306"})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	if pool.Stats().MaxOpenConnections != 20 {
		t.Fatal("pool limit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(Ping(ctx, db), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}
