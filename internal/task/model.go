package task

import "time"

type Task struct {
	ID            uint64     `json:"id" gorm:"column:id"`
	UserID        uint64     `json:"user_id" gorm:"column:user_id"`
	Status        string     `json:"status" gorm:"column:status"`
	TaskNo        string     `json:"task_no" gorm:"column:task_no"`
	Name          string     `json:"name" gorm:"column:name"`
	Concurrency   int        `json:"concurrency" gorm:"column:concurrency"`
	TimeoutMS     int        `json:"timeout_ms" gorm:"column:timeout_ms"`
	TaskTimeoutMS int        `json:"task_timeout_ms" gorm:"column:task_timeout_ms"`
	Total         int        `json:"total_count" gorm:"column:total_count"`
	Completed     int        `json:"completed_count" gorm:"column:completed_count"`
	Passed        int        `json:"passed_count" gorm:"column:passed_count"`
	Failed        int        `json:"failed_count" gorm:"column:failed_count"`
	Warnings      int        `json:"warning_count" gorm:"column:warning_count"`
	Errors        int        `json:"error_count" gorm:"column:error_count"`
	Skipped       int        `json:"skipped_count" gorm:"column:skipped_count"`
	Cancelled     int        `json:"cancelled_count" gorm:"column:cancelled_count"`
	Estimated     int        `json:"estimated_requests" gorm:"column:estimated_requests"`
	Snapshot      string     `json:"-" gorm:"column:config_snapshot"`
	Key           *string    `json:"-" gorm:"column:idempotency_key"`
	ErrorCode     string     `json:"error_code" gorm:"column:error_code"`
	StartedAt     *time.Time `json:"started_at" gorm:"column:started_at"`
	FinishedAt    *time.Time `json:"finished_at" gorm:"column:finished_at"`
	CreatedAt     time.Time  `json:"created_at" gorm:"column:created_at"`
	UpdatedAt     time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

func (Task) TableName() string { return "inspection_tasks" }

type Execution struct {
	ID           uint64     `json:"id" gorm:"column:id"`
	TaskID       uint64     `json:"task_id" gorm:"column:task_id"`
	ExecutionID  string     `json:"execution_id" gorm:"column:execution_id"`
	ProviderID   uint64     `json:"provider_id" gorm:"column:provider_id"`
	ModelID      uint64     `json:"model_id" gorm:"column:model_id"`
	ModelCode    string     `json:"model_code" gorm:"column:model_code"`
	Status       string     `json:"status" gorm:"column:status"`
	ProviderName string     `json:"provider_name" gorm:"column:provider_name"`
	ModelName    string     `json:"model_name" gorm:"column:model_name"`
	Target       string     `json:"-" gorm:"column:target"`
	Kind         string     `json:"execution_type" gorm:"column:execution_type"`
	Stream       bool       `json:"stream" gorm:"column:stream"`
	Attempted    bool       `json:"attempted" gorm:"column:attempted"`
	HTTP         *int       `json:"upstream_http_status" gorm:"column:upstream_http_status"`
	TTFT         *int64     `json:"ttft_ms" gorm:"column:ttft_ms"`
	Duration     *int64     `json:"duration_ms" gorm:"column:duration_ms"`
	Prompt       *int       `json:"prompt_tokens" gorm:"column:prompt_tokens"`
	Completion   *int       `json:"completion_tokens" gorm:"column:completion_tokens"`
	Total        *int       `json:"total_tokens" gorm:"column:total_tokens"`
	ErrorCode    string     `json:"error_code" gorm:"column:error_code"`
	StartedAt    *time.Time `json:"started_at" gorm:"column:started_at"`
	FinishedAt   *time.Time `json:"finished_at" gorm:"column:finished_at"`
	CreatedAt    time.Time  `json:"created_at" gorm:"column:created_at"`
	UpdatedAt    time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

func (Execution) TableName() string { return "inspection_executions" }

type Result struct {
	ID          uint64     `json:"id" gorm:"column:id"`
	TaskID      uint64     `json:"task_id" gorm:"column:task_id"`
	ExecutionID string     `json:"execution_id" gorm:"column:execution_id"`
	ProviderID  uint64     `json:"provider_id" gorm:"column:provider_id"`
	ModelID     uint64     `json:"model_id" gorm:"column:model_id"`
	ModelCode   string     `json:"model_code" gorm:"column:model_code"`
	Status      string     `json:"status" gorm:"column:status"`
	Code        string     `json:"case_code" gorm:"column:case_code"`
	Name        string     `json:"case_name" gorm:"column:case_name"`
	Version     int        `json:"case_version" gorm:"column:case_version"`
	Category    string     `json:"category" gorm:"column:category"`
	Required    bool       `json:"is_required" gorm:"column:is_required"`
	Expected    string     `json:"expected_summary" gorm:"column:expected_summary"`
	Actual      string     `json:"actual_summary" gorm:"column:actual_summary"`
	Reason      string     `json:"reason_code" gorm:"column:reason_code"`
	StartedAt   *time.Time `json:"started_at" gorm:"column:started_at"`
	FinishedAt  *time.Time `json:"finished_at" gorm:"column:finished_at"`
	CreatedAt   time.Time  `json:"created_at" gorm:"column:created_at"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

func (Result) TableName() string { return "inspection_results" }
