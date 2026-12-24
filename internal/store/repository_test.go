package store

import (
	"context"
	"errors"
	"testing"

	"go-llm-inspector/internal/config"
	"go-llm-inspector/internal/database"
)

func TestRepoCancel(t *testing.T) {
	db, err := database.Open(config.Config{Host: "127.0.0.1", DBPort: "3306"})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := db.DB()
	defer p.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := New(db)
	if !errors.Is(r.Find(ctx, 1, &User{}, false), context.Canceled) {
		t.Error("find ignored cancel")
	}
	if !errors.Is(r.Tx(ctx, func(Repo) error { return nil }), context.Canceled) {
		t.Error("tx ignored cancel")
	}
}
