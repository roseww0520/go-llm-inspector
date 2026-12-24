package chat

import (
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"time"
)

func record(actor store.Actor, model store.Model, stream, started bool, m upstream.Metrics, err error) calllog.Record {
	row := calllog.Record{RequestID: actor.RequestID, UserID: actor.ID, ProviderID: model.ProviderID, ModelID: model.ID, ModelCode: model.Code,
		Stream: stream, Status: "success", HTTPStatus: 200, TTFT: m.TTFT, Duration: m.Duration, Prompt: m.Prompt, Completion: m.Completion, Total: m.Total,
		StartedAt: m.StartedAt.UTC(), FinishedAt: m.StartedAt.Add(time.Duration(m.Duration) * time.Millisecond).UTC()}
	if m.Status != 0 {
		row.UpstreamStatus = &m.Status
	}
	if err != nil {
		e := publicError(err)
		if !started {
			row.HTTPStatus = e.Status
		}
		code, msg := e.Code, e.Message
		row.ErrorCode, row.ErrorMessage = &code, &msg
		switch e {
		case a.Timeout:
			row.Status = "timeout"
		case a.Cancelled:
			row.Status = "cancelled"
		default:
			row.Status = "failed"
		}
	}
	return row
}
