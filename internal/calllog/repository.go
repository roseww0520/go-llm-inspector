package calllog

import (
	"context"
	"gorm.io/gorm"
)

type repository struct{ db *gorm.DB }

func (r repository) insert(ctx context.Context, row *Record) error {
	return r.db.WithContext(ctx).Create(row).Error
}

func (r repository) find(ctx context.Context, user, id uint64) (Record, error) {
	db := r.db.WithContext(ctx)
	if user != 0 {
		db = db.Where("user_id = ?", user)
	}
	var row Record
	err := db.First(&row, id).Error
	return row, err
}

func (r repository) list(ctx context.Context, q Query) ([]Record, int64, error) {
	db := r.db.WithContext(ctx).Model(&Record{})
	if q.UserID > 0 {
		db = db.Where("user_id = ?", q.UserID)
	}
	if q.ProviderID > 0 {
		db = db.Where("provider_id = ?", q.ProviderID)
	}
	if q.ModelID > 0 {
		db = db.Where("model_id = ?", q.ModelID)
	}
	if q.RequestID != "" {
		db = db.Where("request_id = ?", q.RequestID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.Stream != nil {
		db = db.Where("stream = ?", *q.Stream)
	}
	if !q.From.IsZero() {
		db = db.Where("started_at >= ?", q.From)
	}
	if !q.To.IsZero() {
		db = db.Where("started_at < ?", q.To)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Record
	err := db.Order("started_at DESC, id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&rows).Error
	return rows, total, err
}
