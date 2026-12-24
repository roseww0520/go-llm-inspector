package calllog

import (
	"context"
	a "go-llm-inspector/internal/apperror"
	"gorm.io/gorm"
	"log/slog"
	"time"
)

type Service struct {
	repo repository
	log  *slog.Logger
}

func New(db *gorm.DB, log *slog.Logger) *Service { return &Service{repository{db}, log} }

func (s *Service) Save(ctx context.Context, row Record) {
	// 断连后仍需保存已发起的调用。收尾不继承取消信号，但有独立期限。
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.repo.insert(end, &row); err != nil {
		s.log.Error("call log insert failed", "request_id", row.RequestID)
	}
}

// Scope 来自已认证身份，只有管理路由可显式申请全局范围。
type Scope struct {
	ID   uint64
	Role string
	All  bool
}

func (s Scope) owner() (uint64, error) {
	if s.ID == 0 || s.All && s.Role != "admin" {
		return 0, a.Forbidden
	}
	if s.All {
		return 0, nil
	}
	return s.ID, nil
}
func (s *Service) Detail(ctx context.Context, scope Scope, id uint64) (Record, error) {
	user, err := scope.owner()
	if err != nil {
		return Record{}, err
	}
	return s.repo.find(ctx, user, id)
}
func (s *Service) List(ctx context.Context, scope Scope, q Query) ([]Record, int64, error) {
	user, err := scope.owner()
	if err != nil {
		return nil, 0, err
	}
	if user != 0 {
		if q.UserID != 0 {
			return nil, 0, a.Forbidden
		}
		q.UserID = user
	}
	return s.repo.list(ctx, q)
}
