// Package budget 统一控制百炼聊天和后台巡检。Redis 控制在途请求，MySQL 保存不可自动过期的预算。
package budget

import (
	"context"
	"errors"
	"github.com/redis/go-redis/v9"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Service struct {
	DB     *gorm.DB
	Redis  *redis.Client
	Origin string
	Limits Limits
}
type Quota struct {
	UserID uint64 `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Micros int64  `json:"micros" binding:"min=0,max=10000000000"`
	Tokens int64  `json:"tokens" binding:"min=0,max=1000000000"`
}

func (Quota) TableName() string      { return "quotas" }
func (ModelGrant) TableName() string { return "model_grants" }
func (Charge) TableName() string     { return "charges" }

type ModelGrant struct {
	UserID     uint64 `json:"-"`
	ModelID    uint64 `json:"model_id"`
	ProviderID uint64 `json:"provider_id"`
	Code       string `json:"code"`
	Chat       bool   `json:"chat"`
	Inspection bool   `json:"inspection"`
}
type Policy struct {
	Quota
	Grants []ModelGrant `json:"grants" binding:"max=3"`
}
type Charge struct {
	Ref             string `gorm:"primaryKey"`
	UserID, ModelID uint64
	Code, State     string
	Micros, Tokens  int64
	CreatedAt       time.Time
}
type Usage struct {
	Micros int64 `json:"micros"`
	Tokens int64 `json:"tokens"`
	Held   int64 `json:"held"`
	Count  int64 `json:"count"`
}
type Summary struct {
	Policy
	Used   Usage `json:"used"`
	Global Usage `json:"global"`
	Limit  Quota `json:"limit"`
}

const MaxOutput = 64
const maxPrompt = 30720

type price struct{ input, output int64 }

// 每个 token 的单价单位为十分之一微元，按请求向上取整。
var prices = map[string]price{"qwen-max": {24, 96}, "qwen3.7-plus": {20, 80}, "kimi-k3.1-pro": {130, 680}}

func Supported(code string) bool         { _, ok := prices[code]; return ok }
func (p price) cost(in, out int64) int64 { return (in*p.input + out*p.output + 9) / 10 }
func (s *Service) Match(m store.Model, p store.Provider) bool {
	return p.BaseURL == s.Origin && s.Origin != "" && p.SecretRef == upstream.BailianKey && p.Protocol == "openai_compatible" && Supported(m.Code)
}
func (s *Service) Check(ctx context.Context, uid uint64, m store.Model, inspection bool) error {
	var g ModelGrant
	err := s.DB.WithContext(ctx).Where("user_id=? AND model_id=?", uid, m.ID).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a.Forbidden
	}
	if err != nil {
		return err
	}
	if g.Code != m.Code || g.ProviderID != m.ProviderID || (inspection && !g.Inspection) || (!inspection && !g.Chat) {
		return a.Forbidden
	}
	return nil
}

func (s *Service) lock(tx *gorm.DB) (Quota, error) {
	var global Quota
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id=0").Take(&global).Error
	return s.Limits.effective(global), err
}

func (s *Service) Save(ctx context.Context, actor store.Actor, uid uint64, in Policy) error {
	if uid == 0 {
		return a.Forbidden
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		global, err := s.lock(tx)
		if err != nil {
			return err
		}
		if in.Micros > global.Micros || in.Tokens > global.Tokens {
			return a.Bad("账户额度不能超过部署的共享总额")
		}
		repo := store.New(tx)
		if err := auth.RequireAdmin(ctx, repo, actor); err != nil {
			return err
		}
		if _, err := repo.SharedUser(ctx, uid); err != nil {
			return err
		}
		in.UserID = uid
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&in.Quota).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id=?", uid).Delete(&ModelGrant{}).Error; err != nil {
			return err
		}
		for _, g := range in.Grants {
			var m store.Model
			var p store.Provider
			if g.ModelID == 0 || !g.Chat && !g.Inspection {
				return a.Bad("授权参数无效")
			}
			if err := repo.Find(ctx, g.ModelID, &m, true); err != nil {
				return err
			}
			if err := repo.Find(ctx, m.ProviderID, &p, true); err != nil {
				return err
			}
			if !s.Match(m, p) || g.ProviderID != p.ID || g.Code != m.Code {
				return a.Forbidden
			}
			g.UserID = uid
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
		}
		return repo.Audit(ctx, actor, "quota", uid, "quota.update")
	})
}

func usage(db *gorm.DB, uid uint64) (Usage, error) {
	var u Usage
	q := db.Model(&Charge{})
	if uid != 0 {
		q = q.Where("user_id=?", uid)
	}
	err := q.Select("COUNT(*) AS count,COALESCE(SUM(micros),0) AS micros,COALESCE(SUM(tokens),0) AS tokens,COALESCE(SUM(IF(state='held',micros,0)),0) AS held").Scan(&u).Error
	return u, err
}
func (s *Service) Summary(ctx context.Context, uid uint64) (v Summary, err error) {
	if uid == 0 {
		return v, a.Forbidden
	}
	db := s.DB.WithContext(ctx)
	v.UserID = uid
	if err = db.Where("user_id=?", uid).Find(&v.Quota).Error; err != nil {
		return
	}
	if err = db.Where("user_id=?", uid).Find(&v.Grants).Error; err != nil {
		return
	}
	if v.Used, err = usage(db, uid); err != nil {
		return
	}
	if err = db.Where("user_id=0").Take(&v.Limit).Error; err != nil {
		return
	}
	v.Limit = s.Limits.effective(v.Limit)
	v.Global, err = usage(db, 0)
	return
}
