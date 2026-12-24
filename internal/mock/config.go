package mock

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"time"
)

type Timing struct {
	First, Interval, Slow, Timeout time.Duration
}

func Load() (string, Timing, error) {
	host := "127.0.0.1"
	if os.Getenv("MOCK_CONTAINER") == "1" {
		host = "0.0.0.0"
	}
	port := os.Getenv("MOCK_PORT")
	if port == "" {
		port = "9090"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", Timing{}, fmt.Errorf("invalid MOCK_PORT")
	}
	t := Timing{First: 100 * time.Millisecond, Interval: 50 * time.Millisecond, Slow: 2 * time.Second, Timeout: 150 * time.Second}
	for key, dst := range map[string]*time.Duration{
		"MOCK_FIRST_DELAY": &t.First, "MOCK_INTERVAL": &t.Interval,
		"MOCK_SLOW_DELAY": &t.Slow, "MOCK_TIMEOUT_DELAY": &t.Timeout,
	} {
		if s := os.Getenv(key); s != "" {
			v, err := time.ParseDuration(s)
			if err != nil || v < 0 || v > 3*time.Minute {
				return "", Timing{}, fmt.Errorf("invalid %s", key)
			}
			*dst = v
		}
	}
	return net.JoinHostPort(host, port), t, nil
}
