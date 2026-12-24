package cache

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limits struct {
	Login, User, Admin int
	Window             time.Duration
}

func LoadLimits() (Limits, error) {
	l := Limits{10, 120, 60, time.Minute}
	for k, p := range map[string]*int{"LIMIT_LOGIN": &l.Login, "LIMIT_USER": &l.User, "LIMIT_ADMIN": &l.Admin} {
		if s := os.Getenv(k); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 1000000 {
				return l, errors.New("invalid " + k)
			}
			*p = n
		}
	}
	if s := os.Getenv("LIMIT_WINDOW"); s != "" {
		d, e := time.ParseDuration(s)
		if e != nil || d < time.Second || d > 24*time.Hour {
			return l, errors.New("invalid LIMIT_WINDOW")
		}
		l.Window = d
	}
	return l, nil
}

// 窗口从首次访问开始，后续请求不延长过期时间。
var count = redis.NewScript(`
local n=redis.call('INCR',KEYS[1])
local ttl=redis.call('PTTL',KEYS[1])
if ttl<0 then
  redis.call('PEXPIRE',KEYS[1],ARGV[1])
  ttl=tonumber(ARGV[1])
end
return {n,ttl}
`)

type Limiter struct {
	client *redis.Client
	window time.Duration
}

func NewLimiter(c *redis.Client, w time.Duration) *Limiter { return &Limiter{c, w} }

func (l *Limiter) Hit(ctx context.Context, key string) (int, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	res, err := count.Run(ctx, l.client, []string{"inspector:rate:" + key}, l.window.Milliseconds()).Int64Slice()
	if err != nil {
		return 0, 0, err
	}
	return int(res[0]), max(1, int((res[1]+999)/1000)), nil
}
