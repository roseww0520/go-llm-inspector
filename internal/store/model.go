package store

import "time"

type Base struct {
	ID                   uint64
	CreatedAt, UpdatedAt time.Time
}

type User struct {
	Base
	Username               string
	PasswordHash           string `json:"-"`
	Nickname, Role, Status string
	TokenVersion           uint64
	LastLoginAt            *time.Time
}

type Provider struct {
	Base
	Name, Protocol, BaseURL string
	SecretRef               string `json:"-"`
	Enabled                 bool
	TimeoutMS               int `gorm:"column:timeout_ms"`
	Priority                int
	Description             string
	CreatedBy               uint64
}

type Model struct {
	Base
	ProviderID                     uint64
	Name, Code, DisplayName        string
	Enabled, SupportStream         bool
	ContextWindow, MaxOutputTokens int
	Description                    string
}

type AuditLog struct {
	ID, UserID, ResourceID                  uint64
	RequestID, Action, ResourceType, Result string
	CreatedAt                               time.Time
}
