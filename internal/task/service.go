package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/inspection"
	"go-llm-inspector/internal/store"
)

type Input struct {
	Name        string   `json:"name" binding:"required,max=128"`
	Models      []uint64 `json:"model_ids" binding:"required"`
	Cases       []string `json:"case_codes" binding:"required"`
	Concurrency int      `json:"concurrency" binding:"min=1"`
	Timeout     *int     `json:"timeout_ms"`
	Budget      *int     `json:"task_timeout_ms"`
	External    bool     `json:"allow_external"`
}
type Resolver interface {
	Resolve(context.Context, uint64) (catalog.Route, error)
}
type Service struct {
	repo     repository
	cfg      Config
	catalog  Resolver
	registry inspection.Registry
	log      *slog.Logger
	closing  atomic.Bool
	started  atomic.Bool
	stop     context.CancelFunc
	stopped  chan struct{}
	wake     chan struct{}
	mu       sync.Mutex
	cancels  map[uint64]context.CancelFunc
}

func New(db *gorm.DB, c Config, r Resolver, l *slog.Logger) *Service {
	return &Service{repo: repository{db}, cfg: c, catalog: r, registry: inspection.NewRegistry(), log: l, stopped: make(chan struct{}), wake: make(chan struct{}, 1), cancels: map[uint64]context.CancelFunc{}}
}
func (s *Service) Cases(category, word string, enabled *bool) []inspection.Case {
	return s.registry.List(category, word, enabled)
}
func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func randomID() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

var validKey = regexp.MustCompile("^[A-Za-z0-9_.:-]{1,128}$")

type Plan struct {
	Requests   int                `json:"estimated_requests"`
	Assertions int                `json:"total_count"`
	Groups     []inspection.Group `json:"groups"`
}

func (s *Service) plan(in Input) (Plan, error) {
	c := s.cfg
	if strings.TrimSpace(in.Name) == "" || len(in.Models) < 1 || len(in.Models) > c.Models || len(in.Cases) > c.Cases || in.Concurrency < 1 || in.Concurrency > c.Global {
		return Plan{}, a.Bad("名称、规模或并发数超出限制")
	}
	if in.Timeout != nil && (*in.Timeout < 1 || *in.Timeout > int(c.CaseTimeout.Milliseconds())) || in.Budget != nil && (*in.Budget < 1 || *in.Budget > int(c.TaskTimeout.Milliseconds())) {
		return Plan{}, a.Bad("调用或任务超时参数非法")
	}
	seen := map[uint64]bool{}
	for _, id := range in.Models {
		if id == 0 || seen[id] {
			return Plan{}, a.Bad("无效或重复模型")
		}
		seen[id] = true
	}
	g, err := s.registry.Plan(in.Cases)
	if err != nil || len(g)*len(in.Models) > c.MaxRequests {
		return Plan{}, a.Bad("用例非法或预计请求过多")
	}
	return Plan{len(g) * len(in.Models), len(in.Models) * len(in.Cases), g}, nil
}
func (s *Service) routes(ctx context.Context, in Input, users ...uint64) ([]catalog.Route, error) {
	var routes []catalog.Route
	for _, id := range in.Models {
		r, err := s.catalog.Resolve(ctx, id)
		if err != nil {
			return nil, err
		}
		if !r.Provider.Mock && (!in.External || !s.cfg.External) {
			return nil, a.Forbidden
		}
		if r.Billing != nil {
			if in.Concurrency != 1 {
				return nil, a.Bad("真实巡检并发数必须为 1")
			}
			if len(users) != 1 {
				return nil, a.Forbidden
			}
			if err := r.Billing.Check(ctx, users[0], r.Model, true); err != nil {
				return nil, err
			}
		}
		routes = append(routes, r)
	}
	return routes, nil
}
func (s *Service) Preview(ctx context.Context, in Input, uid uint64) (Plan, error) {
	p, err := s.plan(in)
	if err != nil {
		return p, err
	}
	_, err = s.routes(ctx, in, uid)
	return p, err
}
func (s *Service) Create(ctx context.Context, actor store.Actor, in Input, key string) (Task, error) {
	var t Task
	if s.closing.Load() {
		return t, a.Unavailable
	}
	if key != "" && !validKey.MatchString(key) {
		return t, a.Bad("幂等键格式错误")
	}
	p, err := s.plan(in)
	if err != nil {
		return t, err
	}
	snapshot, _ := json.Marshal(in)
	routes, routeErr := s.routes(ctx, in, actor.ID)
	// 同一用户创建时短暂锁定用户行，使限额检查与幂等性判断串行。
	err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u store.User
		if err := tx.Clauses(lock).First(&u, actor.ID).Error; err != nil {
			return err
		}
		if u.Status != "enabled" || u.TokenVersion != actor.Version {
			return a.Unauthorized
		}
		if key != "" {
			err := tx.Where("user_id=? AND idempotency_key=?", actor.ID, key).First(&t).Error
			if err == nil {
				if t.Snapshot != string(snapshot) {
					return a.Conflict
				}
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		var n int64
		if err := tx.Model(&Task{}).Where("user_id=? AND status IN ?", actor.ID, []string{"queued", "running", "cancelling"}).Count(&n).Error; err != nil {
			return err
		}
		if n >= int64(s.cfg.UserTasks) {
			return a.Limited
		}
		if routeErr != nil {
			return routeErr
		}
		t = Task{UserID: actor.ID, TaskNo: "TASK-" + randomID(), Name: strings.TrimSpace(in.Name), Status: "queued", Concurrency: in.Concurrency, Snapshot: string(snapshot), Total: p.Assertions, Estimated: p.Requests, TimeoutMS: int(s.cfg.CaseTimeout.Milliseconds()), TaskTimeoutMS: int(s.cfg.TaskTimeout.Milliseconds())}
		if in.Timeout != nil {
			t.TimeoutMS = *in.Timeout
		}
		if in.Budget != nil {
			t.TaskTimeoutMS = *in.Budget
		}
		if key != "" {
			t.Key = &key
		}
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		var execs []Execution
		var rows []Result
		for _, g := range p.Groups {
			for _, r := range routes {
				m := r.Model
				id := randomID()
				execs = append(execs, Execution{ExecutionID: id, TaskID: t.ID, ProviderID: m.ProviderID, ProviderName: r.Provider.Name, ModelID: m.ID, ModelName: m.DisplayName, ModelCode: m.Code, Kind: g.Kind, Target: r.Provider.URL, Stream: g.Kind == "stream", Status: "pending"})
				for _, c := range g.Cases {
					rows = append(rows, Result{ExecutionID: id, TaskID: t.ID, ProviderID: m.ProviderID, ModelID: m.ID, ModelCode: m.Code, Code: c.Code, Name: c.Name, Version: c.Version, Category: c.Category, Required: c.Required, Expected: c.Description, Status: "pending"})
				}
			}
		}
		if err := tx.Create(&execs).Error; err != nil {
			return err
		}
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
		return store.New(tx).Audit(ctx, actor, "task", t.ID, "create")
	})
	if err == nil {
		s.notify()
	}
	return t, err
}

var lock = clause.Locking{Strength: "UPDATE"}

func (s *Service) Cancel(ctx context.Context, actor store.Actor, all bool, id uint64) (Task, error) {
	var t Task
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := owned(tx.Clauses(lock), actor.ID, all).First(&t, id).Error; err != nil {
			return err
		}
		switch t.Status {
		case "cancelled", "cancelling":
			return nil
		case "queued":
			if err := finish(tx, &t, "cancelled", "USER_CANCELLED"); err != nil {
				return err
			}
		case "running":
			t.Status = "cancelling"
			if err := tx.Save(&t).Error; err != nil {
				return err
			}
		default:
			return a.Conflict
		}
		return store.New(tx).Audit(ctx, actor, "task", id, "cancel")
	})
	if err == nil {
		s.mu.Lock()
		cancel := s.cancels[id]
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		s.notify()
	}
	return t, err
}

func dbDeadline() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Second)
}
