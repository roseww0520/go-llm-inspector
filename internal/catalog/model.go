package catalog

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/auth"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
)

type ModelInput struct {
	ProviderID  uint64 `json:"provider_id" binding:"required"`
	Name        string `json:"name" binding:"required,max=128"`
	Code        string `json:"code" binding:"required,max=128"`
	DisplayName string `json:"display_name" binding:"required,max=128"`
	Enabled     bool   `json:"enabled"`
	Stream      bool   `json:"support_stream"`
	Window      int    `json:"context_window" binding:"min=0,max=2147483647"`
	MaxOutput   int    `json:"max_output_tokens" binding:"min=0,max=2147483647"`
	Description string `json:"description" binding:"max=512"`
}

type Model struct {
	ID uint64 `json:"id"`
	ModelInput
}

type Available struct {
	FixedTemperature *float64 `json:"fixed_temperature,omitempty"`
	External         bool     `json:"external,omitempty"`
	Chat             bool     `json:"can_chat,omitempty"`
	Inspection       bool     `json:"can_inspect,omitempty"`
	ID               uint64   `json:"id"`
	Code             string   `json:"code"`
	DisplayName      string   `json:"display_name"`
	Stream           bool     `json:"support_stream"`
	Window           int      `json:"context_window"`
	MaxOutput        int      `json:"max_output_tokens"`
}

func model(m store.Model) Model {
	return Model{m.ID, ModelInput{m.ProviderID, m.Name, m.Code, m.DisplayName, m.Enabled, m.SupportStream, m.ContextWindow, m.MaxOutputTokens, m.Description}}
}

func public(m store.Model) Available {
	return Available{ID: m.ID, Code: m.Code, DisplayName: m.DisplayName, Stream: m.SupportStream, Window: m.ContextWindow, MaxOutput: m.MaxOutputTokens}
}

func (s *Service) Available(ctx context.Context, uid uint64) ([]Available, error) {
	rows, e := s.repo.Available(ctx, uid)
	out := make([]Available, 0, len(rows))
	for _, row := range rows {
		v := public(row.Model)
		if s.Billing != nil {
			p := store.Provider{Protocol: row.Protocol, BaseURL: row.Origin, SecretRef: row.Reference}
			if !s.allowed(p) {
				continue
			}
			if row.Origin != s.mock {
				if !s.Billing.Match(row.Model, p) || !row.Chat && !row.Inspection {
					continue
				}
				v.FixedTemperature = upstream.BailianTemperature(row.Code)
				v.External, v.Chat, v.Inspection = true, row.Chat, row.Inspection
				if v.MaxOutput == 0 || v.MaxOutput > budget.MaxOutput {
					v.MaxOutput = budget.MaxOutput
				}
			}
		}
		out = append(out, v)
	}
	return out, e
}

func (s *Service) Models(ctx context.Context, q store.Query) ([]Model, int64, error) {
	var rows []store.Model
	n, e := s.repo.List(ctx, q, &rows)
	out := make([]Model, 0, len(rows))
	for _, m := range rows {
		out = append(out, model(m))
	}
	return out, n, e
}

func (s *Service) Model(ctx context.Context, id uint64) (Model, error) {
	var m store.Model
	err := s.repo.Find(ctx, id, &m, false)
	return model(m), err
}

func valid(code string) bool {
	return strings.TrimSpace(code) == code && code != "" && utf8.RuneCountInString(code) <= 128
}

func (s *Service) SaveModel(ctx context.Context, actor store.Actor, id uint64, in *ModelInput, enabled *bool) (Model, error) {
	var m store.Model
	err := s.repo.Tx(ctx, func(tx store.Repo) error {
		if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		if in != nil {
			if !valid(in.Code) || strings.TrimSpace(in.DisplayName) == "" || strings.TrimSpace(in.Name) == "" {
				return a.Bad("模型名称或编码无效")
			}
			if err := tx.Find(ctx, in.ProviderID, &store.Provider{}, true); err != nil {
				return err
			}
		}
		if id != 0 {
			if err := tx.Find(ctx, id, &m, true); err != nil {
				return err
			}
		}
		action := "update"
		if enabled != nil {
			m.Enabled = *enabled
			action = "status"
		} else {
			m.ProviderID, m.Name, m.Code, m.DisplayName = in.ProviderID, in.Name, in.Code, in.DisplayName
			m.Enabled, m.SupportStream, m.ContextWindow, m.MaxOutputTokens, m.Description = in.Enabled, in.Stream, in.Window, in.MaxOutput, in.Description
		}
		if id == 0 {
			action = "create"
			if err := tx.Create(ctx, &m); err != nil {
				return err
			}
		} else if err := tx.Save(ctx, &m); err != nil {
			return err
		}
		return tx.Audit(ctx, actor, "model", m.ID, action)
	})
	return model(m), err
}

func (s *Service) DeleteModel(ctx context.Context, actor store.Actor, id uint64) error {
	return s.remove(ctx, actor, id, "model", &store.Model{})
}

type SyncResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

func (s *Service) Sync(ctx context.Context, actor store.Actor, id uint64) (SyncResult, error) {
	var result SyncResult
	var p store.Provider
	if err := s.repo.Find(ctx, id, &p, false); err != nil {
		return result, err
	}
	client, err := s.authorized(p)
	if err != nil {
		return result, err
	}
	// 远程调用在事务之外，写入前再复核授权与服务身份。
	call, cancel := context.WithTimeout(ctx, time.Duration(p.TimeoutMS)*time.Millisecond)
	defer cancel()
	models, _, err := client.Models(call)
	if err != nil {
		return result, a.Upstream
	}
	err = s.repo.Tx(ctx, func(tx store.Repo) error {
		if err := auth.RequireAdmin(ctx, tx, actor); err != nil {
			return err
		}
		var current store.Provider
		if err := tx.Find(ctx, id, &current, true); err != nil {
			return err
		}
		if !current.Enabled || current.BaseURL != p.BaseURL || current.SecretRef != p.SecretRef || !s.allowed(current) {
			return a.Conflict
		}
		for _, item := range models {
			if s.Billing != nil && p.BaseURL == s.Billing.Origin && !budget.Supported(item.ID) {
				result.Skipped++
				continue
			}
			if !valid(item.ID) {
				result.Failed++
				continue
			}
			exists, err := tx.HasCode(ctx, id, item.ID)
			if err != nil {
				return err
			}
			if exists {
				result.Skipped++
				continue
			}
			m := store.Model{ProviderID: id, Code: item.ID, Name: item.ID, DisplayName: item.ID, Enabled: true, SupportStream: true}
			if err := tx.Create(ctx, &m); err != nil {
				return err
			}
			if err := tx.Audit(ctx, actor, "model", m.ID, "sync_create"); err != nil {
				return err
			}
			result.Added++
		}
		return tx.Audit(ctx, actor, "provider", id, "sync")
	})
	if err != nil {
		return SyncResult{}, err
	}
	return result, nil
}
