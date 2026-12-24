package catalog

import (
	"context"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"time"
)

// Route 只暴露已绑定的客户端，聊天模块不需要服务地址和凭据。
type Route struct {
	Billing  *budget.Service
	Provider Provider
	Model    store.Model
	Client   upstream.Client
	Timeout  time.Duration
}

func (s *Service) Resolve(ctx context.Context, id uint64) (Route, error) {
	var m store.Model
	if err := s.repo.Find(ctx, id, &m, false); err != nil {
		return Route{}, err
	}
	if !m.Enabled {
		return Route{}, a.Missing
	}
	var p store.Provider
	if err := s.repo.Find(ctx, m.ProviderID, &p, false); err != nil {
		return Route{}, err
	}
	client, err := s.authorized(p)
	if err != nil {
		return Route{}, err
	}
	var billing *budget.Service
	if p.BaseURL != s.mock && s.Billing != nil { // 未定价的外部服务不可参与推理。
		if !s.Billing.Match(m, p) {
			return Route{}, a.Forbidden
		}
		billing = s.Billing
	}
	return Route{billing, s.provider(p), m, client, time.Duration(p.TimeoutMS) * time.Millisecond}, nil
}

func (s *Service) authorized(p store.Provider) (upstream.Client, error) {
	if !s.allowed(p) {
		return nil, a.Forbidden
	}
	if !p.Enabled || p.TimeoutMS < 1 || p.TimeoutMS > 120000 {
		return nil, a.Conflict
	}
	if p.BaseURL == s.mock {
		return s.client, nil
	}
	cl := s.gateways[p.BaseURL]
	if cl == nil {
		return nil, a.Forbidden
	}
	return cl, nil
}
