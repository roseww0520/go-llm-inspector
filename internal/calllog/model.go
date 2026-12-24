package calllog

import "time"

// 记录只允许保存结构化元数据，不能包含消息、原始错误或凭据。
type Record struct {
	ID             uint64    `json:"id"`
	RequestID      string    `json:"request_id"`
	UserID         uint64    `json:"user_id"`
	ProviderID     uint64    `json:"provider_id"`
	ModelID        uint64    `json:"model_id"`
	ModelCode      string    `json:"model_code"`
	Stream         bool      `json:"stream"`
	Status         string    `json:"status"`
	HTTPStatus     int       `json:"http_status" gorm:"column:http_status"`
	UpstreamStatus *int      `json:"upstream_http_status" gorm:"column:upstream_http_status"`
	TTFT           *int64    `json:"ttft_ms" gorm:"column:ttft_ms"`
	Duration       int64     `json:"duration_ms" gorm:"column:duration_ms"`
	Prompt         *int      `json:"prompt_tokens" gorm:"column:prompt_tokens"`
	Completion     *int      `json:"completion_tokens" gorm:"column:completion_tokens"`
	Total          *int      `json:"total_tokens" gorm:"column:total_tokens"`
	ErrorCode      *int      `json:"error_code"`
	ErrorMessage   *string   `json:"error_message"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	CreatedAt      time.Time `json:"created_at"`
}

func (Record) TableName() string { return "llm_call_logs" }

type Query struct {
	Page, Size                  int
	ModelID, ProviderID, UserID uint64
	Status, RequestID           string
	Stream                      *bool
	From, To                    time.Time
}
