package cache

import (
	"context"
	"os"
	"testing"
)

func TestConfig(t *testing.T) {
	t.Setenv("REDIS_POOL_SIZE", "0")
	if _, err := Open(); err == nil {
		t.Fatal("pool")
	}
	t.Setenv("REDIS_POOL_SIZE", "16")
	t.Setenv("REDIS_READ_TIMEOUT", "-1s")
	if _, err := Open(); err == nil {
		t.Fatal("timeout")
	}
	t.Setenv("REDIS_READ_TIMEOUT", "1s")
	c, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if Ready(func(context.Context) error { return nil }, c)(t.Context()) == nil {
		t.Fatal("closed redis ready")
	}
	if Ready(func(context.Context) error { return context.Canceled }, c)(t.Context()) != context.Canceled {
		t.Fatal("db failure")
	}
}

func TestPing(t *testing.T) {
	if os.Getenv("INSPECTOR_INTEGRATION") != "1" || os.Getenv("REDIS_ADDR") != "127.0.0.1:40379" {
		t.Skip("isolated redis only")
	}
	c, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if Ready(func(context.Context) error { return nil }, c)(t.Context()) != nil {
		t.Fatal("redis")
	}
}
