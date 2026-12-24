package cache

import (
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimits(t *testing.T) {
	t.Setenv("LIMIT_WINDOW", "1s")
	t.Setenv("LIMIT_USER", "2")
	if l, e := LoadLimits(); e != nil || l.User != 2 {
		t.Fatal("limits")
	}
	t.Setenv("LIMIT_WINDOW", "0s")
	if _, e := LoadLimits(); e == nil {
		t.Error("window")
	}
	t.Setenv("LIMIT_USER", "-1")
	if _, e := LoadLimits(); e == nil {
		t.Error("invalid limit")
	}
}

func TestConcurrentLimit(t *testing.T) {
	if os.Getenv("INSPECTOR_INTEGRATION") != "1" || os.Getenv("REDIS_ADDR") != "127.0.0.1:40379" {
		t.Skip("isolated redis only")
	}
	c, e := Open()
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	l := NewLimiter(c, time.Second)
	key := "user:" + strconv.FormatInt(time.Now().UnixNano(), 10)
	var passed atomic.Int64
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() {
			n, _, err := l.Hit(t.Context(), key)
			if err != nil {
				t.Error("hit")
			} else if n <= 10 {
				passed.Add(1)
			}
		})
	}
	wg.Wait()
	if passed.Load() != 10 {
		t.Fatal("over limit", passed.Load())
	}
	for _, other := range []string{key + "1", "admin:" + key} {
		if n, _, e := l.Hit(t.Context(), other); e != nil || n != 1 {
			t.Fatal("isolation")
		}
	}
	ttl, err := c.PTTL(t.Context(), "inspector:rate:"+key).Result()
	if err != nil || ttl <= 0 || ttl > time.Second {
		t.Fatal("ttl")
	}
	time.Sleep(ttl + 50*time.Millisecond)
	if n, _, e := l.Hit(t.Context(), key); e != nil || n != 1 {
		t.Fatal("new window")
	}
	c.Close()
	if _, _, e := l.Hit(t.Context(), key); e == nil {
		t.Fatal("closed")
	}
}
