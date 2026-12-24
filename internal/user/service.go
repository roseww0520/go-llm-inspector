package user

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/store"
)

type Service struct {
	repo   store.Repo
	tokens *auth.Tokens
	dummy  []byte
}

func New(repo store.Repo, tokens *auth.Tokens) *Service {
	b := make([]byte, 32)
	rand.Read(b)
	hash, err := bcrypt.GenerateFromPassword(b, bcrypt.DefaultCost)
	if err != nil {
		panic("bcrypt initialization failed")
	}
	return &Service{repo, tokens, hash}
}

type View struct {
	ID          uint64     `json:"id"`
	Username    string     `json:"username"`
	Nickname    string     `json:"nickname"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

func view(u store.User) View {
	return View{u.ID, u.Username, u.Nickname, u.Role, u.Status, u.LastLoginAt}
}

type Session struct {
	Token   string `json:"access_token"`
	Type    string `json:"token_type"`
	Expires int64  `json:"expires_in"`
	User    View   `json:"user"`
}

type Create struct {
	Username string `json:"username" binding:"required,min=3,max=64,alphanum"`
	Password string `json:"password" binding:"required"`
	Nickname string `json:"nickname" binding:"max=80"`
	Role     string `json:"role" binding:"required,oneof=admin user"`
}

func hash(p string) (string, error) {
	if len(p) < 12 || len(p) > 72 || strings.TrimSpace(p) == "" {
		return "", a.Bad("密码长度应为 12 至 72 字节，不能全为空白")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func (s *Service) Login(ctx context.Context, name, password string) (Session, error) {
	var out Session
	if len(password) > 72 {
		return out, a.Login
	}
	u, err := s.repo.ByName(ctx, name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return out, a.Login
	}
	if err != nil {
		return out, a.Unavailable
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil || u.Status != "enabled" {
		return out, a.Login
	}
	// bcrypt 在事务外执行。拿到行锁后确认密码版本未变化。
	err = s.repo.Tx(ctx, func(tx store.Repo) error {
		var current store.User
		if err := tx.Find(ctx, u.ID, &current, true); err != nil {
			return err
		}
		if current.TokenVersion != u.TokenVersion || current.Status != "enabled" {
			return a.Login
		}
		now := time.Now().UTC()
		current.LastLoginAt = &now
		u = current
		return tx.Save(ctx, &current)
	})
	if err != nil {
		return out, err
	}
	tok, ttl, err := s.tokens.Issue(u.ID, u.TokenVersion, u.Role)
	return Session{tok, "Bearer", ttl, view(u)}, err
}

func (s *Service) Authenticate(ctx context.Context, raw string) (View, uint64, error) {
	id, v, role, err := s.tokens.Verify(raw)
	if err != nil {
		return View{}, 0, a.Unauthorized
	}
	var u store.User
	err = s.repo.Find(ctx, id, &u, false)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return View{}, 0, a.Unavailable
	}
	if err != nil || u.Status != "enabled" || v != u.TokenVersion || role != u.Role {
		return View{}, 0, a.Unauthorized
	}
	return view(u), v, nil
}

func (s *Service) Get(ctx context.Context, id uint64) (View, error) {
	var u store.User
	err := s.repo.Find(ctx, id, &u, false)
	return view(u), err
}

func (s *Service) List(ctx context.Context, q store.Query) ([]View, int64, error) {
	var rows []store.User
	q.Enabled = nil
	q.ProviderID = 0
	n, err := s.repo.List(ctx, q, &rows)
	out := make([]View, 0, len(rows))
	for _, u := range rows {
		out = append(out, view(u))
	}
	return out, n, err
}

func (s *Service) Create(ctx context.Context, actor store.Actor, in Create) (View, error) {
	return s.insert(ctx, actor, in, false)
}

func (s *Service) Bootstrap(ctx context.Context, password string) error {
	_, err := s.insert(ctx, store.Actor{RequestID: "bootstrap"}, Create{Username: "admin", Role: "admin", Password: password}, true)
	return err
}

func (s *Service) insert(ctx context.Context, actor store.Actor, in Create, bootstrap bool) (View, error) {
	h, err := hash(in.Password)
	if err != nil {
		return View{}, err
	}
	u := store.User{Username: in.Username, Nickname: in.Nickname, Role: in.Role, Status: "enabled", TokenVersion: 1, PasswordHash: h}
	err = s.repo.Tx(ctx, func(tx store.Repo) error {
		if bootstrap {
			admins, e := tx.Admins(ctx)
			if e != nil {
				return e
			}
			if len(admins) > 0 {
				return a.Conflict
			}
		} else if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		if err := tx.Create(ctx, &u); err != nil {
			return err
		}
		if bootstrap {
			actor.ID = u.ID
		}
		return tx.Audit(ctx, actor, "user", u.ID, "create")
	})
	return view(u), err
}

type Update struct {
	Nickname string `json:"nickname" binding:"max=80"`
	Role     string `json:"role" binding:"required,oneof=admin user"`
}

func protect(actor store.Actor, u store.User, admins int, role, status string) error {
	if actor.ID == u.ID && status == "disabled" {
		return a.Forbidden
	}
	if u.Role == "admin" && u.Status == "enabled" && admins <= 1 && (role != "admin" || status != "enabled") {
		return a.Conflict
	}
	return nil
}

func (s *Service) Manage(ctx context.Context, actor store.Actor, id uint64, update *Update, status string) (View, error) {
	var u store.User
	err := s.repo.Tx(ctx, func(tx store.Repo) error {
		admins, err := tx.Admins(ctx)
		if err != nil {
			return err
		}
		if err = auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		if err = tx.Find(ctx, id, &u, true); err != nil {
			return err
		}
		role, action := u.Role, "status"
		if update != nil {
			role, status, action = update.Role, u.Status, "update"
			u.Nickname = update.Nickname
		}
		if err = protect(actor, u, len(admins), role, status); err != nil {
			return err
		}
		if u.Role != role || u.Status != status {
			u.TokenVersion++
		}
		u.Role, u.Status = role, status
		if err = tx.Save(ctx, &u); err != nil {
			return err
		}
		return tx.Audit(ctx, actor, "user", id, action)
	})
	return view(u), err
}

func (s *Service) Change(ctx context.Context, actor store.Actor, old, next string) error {
	var u store.User
	if err := s.repo.Find(ctx, actor.ID, &u, false); err != nil {
		return err
	}
	if len(old) > 72 || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(old)) != nil {
		return a.Login
	}
	return s.revoke(ctx, actor, actor.ID, "password", next)
}

func (s *Service) Reset(ctx context.Context, actor store.Actor, id uint64, next string) error {
	return s.revoke(ctx, actor, id, "reset", next)
}

func (s *Service) Logout(ctx context.Context, actor store.Actor) error {
	return s.revoke(ctx, actor, actor.ID, "logout", "")
}

func (s *Service) revoke(ctx context.Context, actor store.Actor, id uint64, action, p string) error {
	var h string
	var err error
	if action != "logout" {
		h, err = hash(p)
		if err != nil {
			return err
		}
	}
	return s.repo.Tx(ctx, func(tx store.Repo) error {
		if action == "reset" {
			if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
				return err
			}
		}
		var u store.User
		if err := tx.Find(ctx, id, &u, true); err != nil {
			return err
		}
		if actor.ID == id && actor.Version != u.TokenVersion {
			return a.Unauthorized
		}
		if h != "" {
			u.PasswordHash = h
		}
		u.TokenVersion++
		if err := tx.Save(ctx, &u); err != nil {
			return err
		}
		return tx.Audit(ctx, actor, "user", id, action)
	})
}
