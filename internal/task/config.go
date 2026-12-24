package task

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Workers, Global, Tasks, Queue, Models, Cases, PerProvider, PerUser, UserTasks, MaxRequests, Tokens int
	TaskTimeout, CaseTimeout, Slow                                                                     time.Duration
	External                                                                                           bool
}

func Load() (Config, error) {
	c := Config{}
	for _, o := range []struct {
		key      string
		p        *int
		def, max int
	}{
		{"WORKERS", &c.Workers, 5, 32}, {"MAX_CONCURRENCY", &c.Global, 10, 32}, {"MAX_TASKS", &c.Tasks, 3, 16},
		{"QUEUE_SIZE", &c.Queue, 100, 500}, {"MAX_MODELS", &c.Models, 10, 20}, {"MAX_CASES", &c.Cases, 30, 50},
		{"MAX_CONCURRENCY_PER_PROVIDER", &c.PerProvider, 3, 16}, {"MAX_CONCURRENCY_PER_USER", &c.PerUser, 3, 16},
		{"MAX_USER_TASKS", &c.UserTasks, 3, 20}, {"MAX_REQUESTS", &c.MaxRequests, 50, 100}, {"MAX_TOKENS", &c.Tokens, 32, 256},
	} {
		*o.p = o.def
		if raw, ok := os.LookupEnv("INSPECTOR_" + o.key); ok {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 || n > o.max {
				return c, fmt.Errorf("invalid INSPECTOR_%s", o.key)
			}
			*o.p = n
		}
	}
	for _, o := range []struct {
		key      string
		p        *time.Duration
		def, max time.Duration
	}{
		{"TASK_TIMEOUT", &c.TaskTimeout, 10 * time.Minute, time.Hour}, {"CASE_TIMEOUT", &c.CaseTimeout, 30 * time.Second, 2 * time.Minute}, {"SLOW_THRESHOLD", &c.Slow, 5 * time.Second, 2 * time.Minute},
	} {
		*o.p = o.def
		if raw, ok := os.LookupEnv("INSPECTOR_" + o.key); ok {
			d, e := time.ParseDuration(raw)
			if e != nil || d < time.Millisecond || d > o.max {
				return c, fmt.Errorf("invalid INSPECTOR_%s", o.key)
			}
			*o.p = d
		}
	}
	switch os.Getenv("INSPECTOR_ALLOW_EXTERNAL") {
	case "true":
		c.External = true
	case "", "false":
	default:
		return c, fmt.Errorf("invalid INSPECTOR_ALLOW_EXTERNAL")
	}
	return c, nil
}
