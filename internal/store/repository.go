package store

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repo struct{ db *gorm.DB }

func (r Repo) SharedUser(ctx context.Context, id uint64) (User, error) {
	var u User
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).First(&u, id).Error
	return u, err
}

func New(db *gorm.DB) Repo { return Repo{db} }

func (r Repo) Tx(ctx context.Context, fn func(Repo) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(New(tx)) })
}

func (r Repo) Create(ctx context.Context, row any) error {
	return r.db.WithContext(ctx).Create(row).Error
}

func (r Repo) Save(ctx context.Context, row any) error {
	// 只更新已加锁、完整加载的实体。显式选择列，保留 false 和 0。
	return r.db.WithContext(ctx).Select("*").Omit("id", "created_at").Updates(row).Error
}

func (r Repo) Delete(ctx context.Context, row any) error {
	return r.db.WithContext(ctx).Delete(row).Error
}

func (r Repo) Find(ctx context.Context, id uint64, row any, lock bool) error {
	q := r.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return q.First(row, id).Error
}

func (r Repo) ByName(ctx context.Context, name string) (User, error) {
	var u User
	err := r.db.WithContext(ctx).Where("username = ?", name).First(&u).Error
	return u, err
}

// 固定顺序锁住可用管理员，序列化可能改变最后一个管理员的操作。
func (r Repo) Admins(ctx context.Context) ([]User, error) {
	var rows []User
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("role = ? AND status = ?", "admin", "enabled").Order("id").Find(&rows).Error
	return rows, err
}

type Query struct {
	Page, Size int
	Search     string
	Enabled    *bool
	ProviderID uint64
}

func (r Repo) List(ctx context.Context, q Query, rows any) (int64, error) {
	db := r.db.WithContext(ctx).Model(rows)
	if q.Search != "" {
		pattern := "%" + q.Search + "%"
		switch rows.(type) {
		case *[]User:
			db = db.Where("username LIKE ?", pattern)
		case *[]Provider:
			db = db.Where("name LIKE ?", pattern)
		case *[]Model:
			db = db.Where("(name LIKE ? OR code LIKE ?)", pattern, pattern)
		}
	}
	if q.Enabled != nil {
		db = db.Where("enabled = ?", *q.Enabled)
	}
	if q.ProviderID != 0 {
		db = db.Where("provider_id = ?", q.ProviderID)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return 0, err
	}
	err := db.Order("id DESC").Limit(q.Size).Offset((q.Page - 1) * q.Size).Find(rows).Error
	return total, err
}

// Listing 只用于内部鉴权，公开目录由 catalog 再映射为白名单字段。
type Listing struct {
	Model
	Origin           string
	Reference        string
	Protocol         string
	Chat, Inspection bool
}

func (r Repo) Available(ctx context.Context, uid uint64) ([]Listing, error) {
	var rows []Listing
	err := r.db.WithContext(ctx).Model(&Model{}).
		Select("models.*,p.base_url AS origin,p.secret_ref AS reference,p.protocol,COALESCE(g.chat,0) AS chat,COALESCE(g.inspection,0) AS inspection").
		Joins("JOIN providers p ON p.id=models.provider_id").
		Joins("LEFT JOIN model_grants g ON g.model_id=models.id AND g.user_id=? AND g.provider_id=p.id AND BINARY g.code=models.code", uid).
		Where("p.enabled AND models.enabled AND p.timeout_ms BETWEEN 1 AND 120000").
		Order("p.priority DESC, models.id").Scan(&rows).Error
	return rows, err
}

func (r Repo) HasCode(ctx context.Context, id uint64, code string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&Model{}).Where("provider_id=? AND code=?", id, code).Count(&n).Error
	return n > 0, err
}

type Actor struct {
	ID, Version uint64
	RequestID   string
}

func (r Repo) Audit(ctx context.Context, a Actor, resource string, id uint64, action string) error {
	return r.Create(ctx, &AuditLog{UserID: a.ID, RequestID: a.RequestID, ResourceType: resource, ResourceID: id, Action: action, Result: "success"})
}
