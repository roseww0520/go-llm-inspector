package budget

import (
	"fmt"
	"os"
	"strconv"
)

// 只有部署者显式配置时才覆盖数据库初始的总额。0 表示不允许新的推理预占。
type Limits struct {
	micros, tokens *int64
}

func LoadLimits() (Limits, error) {
	var c Limits
	for _, item := range []struct {
		key    string
		max    int64
		target **int64
	}{
		{"INSPECTOR_BUDGET_MICROS", 10000000000, &c.micros},
		{"INSPECTOR_BUDGET_TOKENS", 1000000000, &c.tokens},
	} {
		raw := os.Getenv(item.key)
		if raw == "" {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 || n > item.max {
			return Limits{}, fmt.Errorf("invalid %s", item.key)
		}
		*item.target = &n
	}
	return c, nil
}

func (l Limits) effective(q Quota) Quota {
	q.Micros = min(q.Micros, 5000000)
	q.Tokens = min(q.Tokens, 1000000)
	if l.micros != nil {
		q.Micros = *l.micros
	}
	if l.tokens != nil {
		q.Tokens = *l.tokens
	}
	return q
}
