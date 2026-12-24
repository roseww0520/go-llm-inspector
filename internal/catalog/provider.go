package catalog

import (
	"context"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
)

type Service struct {
	Billing  *budget.Service
	repo     store.Repo
	mock     string
	client   *upstream.OpenAI
	refs     map[string]string
	gateways map[string]*upstream.OpenAI
}

// 旧版引用仍可用于配置管理，但只有专用命名空间中的密钥可以注入。
var gatewayRef = regexp.MustCompile("^NEW_API_[A-Z0-9_]+_KEY$")
var refPattern = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,127}$")

func New(r store.Repo, mock, targets string) (*Service, error) {
	if mock == "" {
		mock = "http://127.0.0.1:9090"
	}
	cl, e := upstream.NewMock(upstream.Config{BaseURL: mock, Timeout: 120 * time.Second})
	if e != nil {
		return nil, e
	}
	s := &Service{nil, r, mock, cl, make(map[string]string), make(map[string]*upstream.OpenAI)}
	if targets != "" {
		for _, pair := range strings.Split(targets, ",") {
			origin, ref, _ := strings.Cut(pair, "=")
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || "https://"+u.Host != origin || u.User != nil || !refPattern.MatchString(ref) || s.refs[origin] != "" {
				return nil, errors.New("invalid PROVIDER_TARGETS")
			}
			s.refs[origin] = ref
			if gatewayRef.MatchString(ref) {
				if key := os.Getenv(ref); key != "" {
					gateway, err := upstream.NewGateway(upstream.Config{BaseURL: origin, Timeout: 120 * time.Second}, key)
					if err != nil {
						return nil, errors.New("invalid gateway configuration")
					}
					s.gateways[origin] = gateway
				}
			}
		}
	}
	return s, nil
}

func (s *Service) ConfigureBilling(b *budget.Service, workspace, key string) error {
	if key != "" {
		origin, cl, err := upstream.NewBailian(workspace, key)
		if err != nil || s.refs[origin] != "" {
			return errors.New("invalid or duplicate Bailian configuration")
		}
		s.refs[origin] = upstream.BailianKey
		s.gateways[origin] = cl
		b.Origin = origin
	}
	s.Billing = b
	return nil
}

func (s *Service) Close() {
	s.client.CloseIdleConnections()
	for _, cl := range s.gateways {
		cl.CloseIdleConnections()
	}
}

type ProviderInput struct {
	Name        string `json:"name" binding:"required,max=64"`
	Protocol    string `json:"protocol" binding:"required"`
	URL         string `json:"base_url" binding:"required,max=512"`
	Ref         string `json:"secret_ref" binding:"max=128"`
	Enabled     bool   `json:"enabled"`
	Timeout     int    `json:"timeout_ms" binding:"required,min=1,max=120000"`
	Priority    int    `json:"priority" binding:"min=0,max=1000000"`
	Description string `json:"description" binding:"max=512"`
}

type Provider struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Protocol    string `json:"protocol"`
	URL         string `json:"base_url"`
	Mock        bool   `json:"is_mock"`
	Enabled     bool   `json:"enabled"`
	Timeout     int    `json:"timeout_ms"`
	Priority    int    `json:"priority"`
	Description string `json:"description"`
}

func (s *Service) provider(p store.Provider) Provider {
	return Provider{p.ID, p.Name, p.Protocol, p.BaseURL, p.BaseURL == s.mock, p.Enabled, p.TimeoutMS, p.Priority, p.Description}
}

func (s *Service) allowed(p store.Provider) bool {
	if p.Protocol != "openai_compatible" {
		return false
	}
	if p.BaseURL == s.mock {
		return p.SecretRef == ""
	}
	ref, ok := s.refs[p.BaseURL]
	return ok && ref == p.SecretRef
}

func (s *Service) Providers(ctx context.Context, q store.Query) ([]Provider, int64, error) {
	var rows []store.Provider
	q.ProviderID = 0
	n, err := s.repo.List(ctx, q, &rows)
	out := make([]Provider, 0, len(rows))
	for _, p := range rows {
		out = append(out, s.provider(p))
	}
	return out, n, err
}

func (s *Service) Provider(ctx context.Context, id uint64) (Provider, error) {
	var p store.Provider
	err := s.repo.Find(ctx, id, &p, false)
	return s.provider(p), err
}

// update 和 status 互斥。写入、状态变更与审计使用同一事务。
func (s *Service) SaveProvider(ctx context.Context, actor store.Actor, id uint64, in *ProviderInput, enabled *bool) (Provider, error) {
	var p store.Provider
	err := s.repo.Tx(ctx, func(tx store.Repo) error {
		if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		if id != 0 {
			if err := tx.Find(ctx, id, &p, true); err != nil {
				return err
			}
		}
		action := "update"
		if enabled != nil {
			action = "status"
			p.Enabled = *enabled
		} else {
			p.Name, p.Protocol, p.BaseURL, p.SecretRef = strings.TrimSpace(in.Name), in.Protocol, in.URL, in.Ref
			p.Enabled, p.TimeoutMS, p.Priority, p.Description = in.Enabled, in.Timeout, in.Priority, in.Description
		}
		if p.Name == "" {
			return a.Bad("服务名称不能为空")
		}
		if (enabled == nil || p.Enabled) && !s.allowed(p) {
			return a.Bad("协议、服务地址或密钥引用未授权")
		}
		if id == 0 {
			action = "create"
			p.CreatedBy = actor.ID
			if err := tx.Create(ctx, &p); err != nil {
				return err
			}
		} else if err := tx.Save(ctx, &p); err != nil {
			return err
		}
		return tx.Audit(ctx, actor, "provider", p.ID, action)
	})
	return s.provider(p), err
}

func (s *Service) DeleteProvider(ctx context.Context, actor store.Actor, id uint64) error {
	return s.remove(ctx, actor, id, "provider", &store.Provider{})
}

func (s *Service) remove(ctx context.Context, actor store.Actor, id uint64, kind string, row any) error {
	return s.repo.Tx(ctx, func(tx store.Repo) error {
		if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		if err := tx.Find(ctx, id, row, true); err != nil {
			return err
		}
		if err := tx.Delete(ctx, row); err != nil {
			return err
		}
		return tx.Audit(ctx, actor, kind, id, "delete")
	})
}
