package cache

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func Open() (*redis.Client, error) {
	o := redis.Options{Addr: os.Getenv("REDIS_ADDR"), Username: os.Getenv("REDIS_USERNAME"), Password: os.Getenv("REDIS_PASSWORD"), PoolSize: 16, DialTimeout: 2 * time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, ContextTimeoutEnabled: true, MaxRetries: -1}
	if o.Addr == "" {
		o.Addr = "127.0.0.1:6379"
	}
	for k, p := range map[string]*int{"REDIS_DB": &o.DB, "REDIS_POOL_SIZE": &o.PoolSize} {
		if s := os.Getenv(k); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 || n > 1024 || k == "REDIS_POOL_SIZE" && n == 0 {
				return nil, errors.New("invalid " + k)
			}
			*p = n
		}
	}
	for k, p := range map[string]*time.Duration{"REDIS_DIAL_TIMEOUT": &o.DialTimeout, "REDIS_READ_TIMEOUT": &o.ReadTimeout, "REDIS_WRITE_TIMEOUT": &o.WriteTimeout} {
		if s := os.Getenv(k); s != "" {
			d, err := time.ParseDuration(s)
			if err != nil || d <= 0 || d > 30*time.Second {
				return nil, errors.New("invalid " + k)
			}
			*p = d
		}
	}
	return redis.NewClient(&o), nil
}

func Ready(db func(context.Context) error, client *redis.Client) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := db(ctx); err != nil {
			return err
		}
		return client.Ping(ctx).Err()
	}
}
