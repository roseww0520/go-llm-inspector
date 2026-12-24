package task

import (
	"context"
	"gorm.io/gorm"
	"time"
)

type Filter struct {
	Page, Size                      int
	Status, Keyword, Code, Category string
	User, Model, Provider           uint64
	From, To                        time.Time
}

func (s *Service) List(ctx context.Context, user uint64, all bool, q Filter) ([]Task, int64, error) {
	db := owned(s.repo.db.WithContext(ctx).Model(&Task{}), user, all)
	if q.Status != "" {
		db = db.Where("status=?", q.Status)
	}
	if q.Keyword != "" {
		db = db.Where("name LIKE ?", "%"+q.Keyword+"%")
	}
	if all && q.User > 0 {
		db = db.Where("user_id=?", q.User)
	}
	if !q.From.IsZero() {
		db = db.Where("created_at>=?", q.From)
	}
	if !q.To.IsZero() {
		db = db.Where("created_at<?", q.To)
	}
	var n int64
	if err := db.Count(&n).Error; err != nil {
		return nil, 0, err
	}
	var ts []Task
	err := db.Order("id DESC").Limit(q.Size).Offset((q.Page - 1) * q.Size).Find(&ts).Error
	return ts, n, err
}
func (s *Service) Get(ctx context.Context, user uint64, all bool, id uint64) (Task, error) {
	var t Task
	err := owned(s.repo.db.WithContext(ctx), user, all).First(&t, id).Error
	return t, err
}
func (s *Service) Results(ctx context.Context, user, id uint64, q Filter) ([]Result, int64, error) {
	if _, err := s.Get(ctx, user, false, id); err != nil {
		return nil, 0, err
	}
	db := s.repo.db.WithContext(ctx).Model(&Result{}).Where("task_id=?", id)
	if q.Status != "" {
		db = db.Where("status=?", q.Status)
	}
	if q.Model > 0 {
		db = db.Where("model_id=?", q.Model)
	}
	if q.Provider > 0 {
		db = db.Where("provider_id=?", q.Provider)
	}
	if q.Category != "" {
		db = db.Where("category=?", q.Category)
	}
	if q.Code != "" {
		db = db.Where("case_code=?", q.Code)
	}
	var n int64
	if err := db.Count(&n).Error; err != nil {
		return nil, 0, err
	}
	var rows []Result
	err := db.Order("id").Limit(q.Size).Offset((q.Page - 1) * q.Size).Find(&rows).Error
	return rows, n, err
}
func (s *Service) Result(ctx context.Context, user, id, result uint64) (Result, error) {
	if _, err := s.Get(ctx, user, false, id); err != nil {
		return Result{}, err
	}
	var row Result
	err := s.repo.db.WithContext(ctx).Where("task_id=?", id).First(&row, result).Error
	return row, err
}

// 同一快照读取进度、执行与结果，避免阶段报告混合多个提交时刻。
func (s *Service) Snapshot(ctx context.Context, user uint64, all bool, id uint64) (t Task, rs []Result, es []Execution, err error) {
	err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := owned(tx, user, all).First(&t, id).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id=?", id).Order("id").Find(&rs).Error; err != nil {
			return err
		}
		return tx.Where("task_id=?", id).Order("id").Find(&es).Error
	})
	return
}
