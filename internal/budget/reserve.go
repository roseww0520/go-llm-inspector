package budget

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/redis/go-redis/v9"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"gorm.io/gorm"
	"time"
)

const slot = "inspector:phase7:inflight"

var release = redis.NewScript("if redis.call('get',KEYS[1]) == ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end")
var Exceeded = &a.Error{Status: 429, Code: 10030, Message: "真实调用额度不足，请检查费用与 Token 预占"}

func fits(q Quota, u Usage, c Charge) bool {
	return c.Micros <= q.Micros-u.Micros && c.Tokens <= q.Tokens-u.Tokens
}

// Reserve 在发出网络请求之前提交预占。结算函数必须在收到最终用量后调用。
func (s *Service) Reserve(ctx context.Context, uid uint64, m store.Model, inspection bool, ref string, output int) (func(upstream.Metrics), error) {
	if !Supported(m.Code) || uid == 0 || ref == "" || output < 1 || output > MaxOutput {
		return nil, a.Forbidden
	}
	if err := s.Check(ctx, uid, m, inspection); err != nil {
		return nil, err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	owner := hex.EncodeToString(nonce[:])
	ok, err := s.Redis.SetNX(ctx, slot, owner, 150*time.Second).Result()
	if err != nil {
		return nil, a.Unavailable
	}
	if !ok {
		return nil, a.Limited
	}
	unlock := func() {
		x, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = release.Run(x, s.Redis, []string{slot}, owner).Err()
	}
	c := Charge{Ref: ref, UserID: uid, ModelID: m.ID, Code: m.Code, State: "held", Micros: prices[m.Code].cost(maxPrompt, int64(output)), Tokens: maxPrompt + int64(output)}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		global, e := s.lock(tx)
		if e != nil {
			return e
		}
		repo := store.New(tx)
		u, e := repo.SharedUser(ctx, uid)
		if e != nil {
			return e
		}
		if u.Status != "enabled" {
			return a.Forbidden
		}
		var current store.Model
		var p store.Provider
		if e = repo.Find(ctx, m.ID, &current, true); e != nil {
			return e
		}
		if e = repo.Find(ctx, m.ProviderID, &p, true); e != nil {
			return e
		}
		if !p.Enabled || !current.Enabled || current.ProviderID != p.ID || current.Code != m.Code || !s.Match(current, p) {
			return a.Forbidden
		}
		scoped := *s
		scoped.DB = tx
		if e = scoped.Check(ctx, uid, m, inspection); e != nil {
			return e
		}
		var q Quota
		if e = tx.Where("user_id=?", uid).Take(&q).Error; errors.Is(e, gorm.ErrRecordNotFound) {
			return a.Forbidden
		} else if e != nil {
			return e
		}
		for _, cap := range []Quota{global, q} {
			used, e := usage(tx, cap.UserID)
			if e != nil {
				return e
			}
			if !fits(cap, used, c) {
				return Exceeded
			}
		}
		return tx.Create(&c).Error
	})
	if err != nil {
		unlock()
		return nil, err
	}
	return func(metrics upstream.Metrics) {
		defer unlock()
		if !reliable(metrics, output) {
			return
		}
		x, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cost := prices[m.Code].cost(int64(*metrics.Prompt), int64(*metrics.Completion))
		// 状态条件保证重复结算无效。数据库不可用时保持原预占。
		s.DB.WithContext(x).Model(&Charge{}).Where("ref=? AND state='held'", ref).Updates(map[string]any{"state": "settled", "micros": cost, "tokens": *metrics.Total})
	}, nil
}

func reliable(m upstream.Metrics, output int) bool {
	return m.Success && !m.UsageEarly && !m.AfterFinish && !m.InvalidUsage && m.Prompt != nil && m.Completion != nil && m.Total != nil &&
		*m.Prompt > 0 && *m.Prompt <= maxPrompt && *m.Completion >= 0 && *m.Completion <= output && *m.Total == *m.Prompt+*m.Completion
}
