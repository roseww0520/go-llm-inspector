package task

import (
	"context"
	"errors"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/inspection"
	"go-llm-inspector/internal/upstream"
	"gorm.io/gorm"
	"time"
)

func (s *Service) StartScheduler(ctx context.Context) error { return s.start(ctx, s.execute) }

func (s *Service) execute(j job) error {
	e := j.exec
	rows, err := s.repo.claim(j.ctx, &e)
	if err != nil || len(rows) == 0 {
		return err
	}
	// 入队后管理员可能禁用、重新指向或更名模型，执行时再次核对快照。
	route, err := s.catalog.Resolve(j.ctx, e.ModelID)
	if j.ctx.Err() != nil {
		return nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && err != a.Missing && err != a.Forbidden && err != a.Conflict {
		return err
	}
	if err != nil || route.Model.ProviderID != e.ProviderID || route.Model.Code != e.ModelCode || route.Provider.URL != e.Target || !route.Provider.Mock && !s.cfg.External || e.Stream && !route.Model.SupportStream {
		e.Status, e.ErrorCode, e.FinishedAt = "skipped", "ROUTE_UNAVAILABLE", utc()
		for i := range rows {
			rows[i].Status, rows[i].Reason, rows[i].Actual, rows[i].FinishedAt = "skipped", e.ErrorCode, "路由、授权或流式能力不可用", e.FinishedAt
		}
		return s.repo.save(e, rows)
	}
	limit := s.cfg.Tokens
	if route.Model.MaxOutputTokens > 0 {
		limit = min(limit, route.Model.MaxOutputTokens)
	}
	call, cancel := context.WithTimeout(j.ctx, min(route.Timeout, time.Duration(j.task.TimeoutMS)*time.Millisecond, s.cfg.CaseTimeout))
	defer cancel()
	if call.Err() != nil {
		return nil
	}
	var settle func(upstream.Metrics)
	if route.Billing != nil {
		// 参数用例明确验证温度 0。供应商只接受固定值时不能用改写后的请求冒充通过。
		if e.Kind == "params" && upstream.BailianTemperature(e.ModelCode) != nil {
			e.Status, e.ErrorCode, e.FinishedAt = "skipped", "FIXED_TEMPERATURE", utc()
			for i := range rows {
				rows[i].Status, rows[i].Reason, rows[i].Actual, rows[i].FinishedAt = "skipped", e.ErrorCode, "该模型固定温度，无法检测零温度参数", e.FinishedAt
			}
			return s.repo.save(e, rows)
		}
		limit = min(limit, budget.MaxOutput)
		if e.Kind == "models" {
			err = route.Billing.Check(call, j.task.UserID, route.Model, true)
		} else {
			settle, err = route.Billing.Reserve(call, j.task.UserID, route.Model, true, "task:"+e.ExecutionID, limit)
		}
		if err != nil {
			e.Status, e.ErrorCode, e.FinishedAt = "skipped", "BUDGET_OR_ACCESS", utc()
			for i := range rows {
				rows[i].Status, rows[i].Reason, rows[i].Actual, rows[i].FinishedAt = "skipped", e.ErrorCode, "未获授权、额度不足或真实通道繁忙", e.FinishedAt
			}
			return s.repo.save(e, rows)
		}
	}
	o := inspection.Execute(call, route.Client, e.Kind, e.ModelCode, limit)
	cancel()
	if settle != nil {
		settle(o.Metrics)
	}
	e.Attempted = !o.StartedAt.IsZero()
	e.FinishedAt = utc()
	if e.Attempted {
		start := o.StartedAt.UTC()
		e.StartedAt = &start
		e.Duration = &o.Duration
	}
	if o.Status != 0 {
		e.HTTP = &o.Status
	}
	e.Prompt, e.Completion, e.Total, e.TTFT = o.Prompt, o.Completion, o.Total, o.TTFT
	e.Status = "success"
	if !o.Success {
		e.Status, e.ErrorCode = "failed", string(o.ErrorType)
		if o.ErrorType == upstream.Timeout {
			e.Status = "timeout"
		}
		if o.ErrorType == upstream.Canceled {
			e.Status = "cancelled"
		}
	}
	for i := range rows {
		v := inspection.Validate(rows[i].Code, o, s.cfg.Slow.Milliseconds())
		rows[i].Status, rows[i].Reason, rows[i].Actual, rows[i].FinishedAt = v.Status, v.Reason, v.Summary, e.FinishedAt
	}
	return s.repo.save(e, rows)
}
