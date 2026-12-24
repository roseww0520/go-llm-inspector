package web

import (
	"github.com/gin-gonic/gin"
	"go-llm-inspector/internal/budget"
	"go-llm-inspector/internal/store"
	"gorm.io/gorm"
	"time"
)

type counts struct {
	Day     string `json:"day,omitempty"`
	Calls   int64  `json:"calls"`
	Success int64  `json:"success"`
	Known   int64  `json:"known"`
	Tokens  int64  `json:"tokens"`
}

func dashboard(db *gorm.DB, uid uint64, now time.Time) (gin.H, error) {
	const fields = "COUNT(*) AS calls, COALESCE(SUM(status='success'),0) AS success, COUNT(total_tokens) AS known, COALESCE(SUM(total_tokens),0) AS tokens"
	rows := func() *gorm.DB { return db.Table("llm_call_logs").Where("user_id=?", uid) }
	var total counts
	if err := rows().Select(fields).Scan(&total).Error; err != nil {
		return nil, err
	}
	today := now.UTC().Truncate(24 * time.Hour)
	start := today.AddDate(0, 0, -6)
	var data []counts
	if err := rows().Where("started_at>=? AND started_at<?", start, today.AddDate(0, 0, 1)).Select("DATE_FORMAT(started_at,'%Y-%m-%d') AS day," + fields).Group("day").Scan(&data).Error; err != nil {
		return nil, err
	}
	series := make([]counts, 7)
	for i := range series {
		day := start.AddDate(0, 0, i).Format(time.DateOnly)
		series[i].Day = day
		for _, row := range data {
			if row.Day == day {
				series[i] = row
			}
		}
	}
	return gin.H{"total": total, "days": series}, nil
}
func governance(normal, admins *gin.RouterGroup, b *budget.Service) {
	normal.GET("/dashboard", handle(func(c *gin.Context) (any, error) {
		return dashboard(b.DB.WithContext(c.Request.Context()), current(c).ID, time.Now())
	}))
	normal.GET("/quota", handle(func(c *gin.Context) (any, error) {
		v, err := b.Summary(c.Request.Context(), current(c).ID)
		if current(c).Role != "admin" {
			return gin.H{"tokens": v.Tokens, "micros": v.Micros, "used": v.Used}, err
		}
		return v, err
	}))
	admins.GET("/quotas/:id", withID(func(c *gin.Context, id uint64) (any, error) {
		return b.Summary(c.Request.Context(), id)
	}))
	admins.PUT("/quotas/:id", withID(func(c *gin.Context, id uint64) (any, error) {
		in, err := body[budget.Policy](c)
		if err != nil {
			return nil, err
		}
		return nil, b.Save(c.Request.Context(), actor(c), id, in)
	}))
	admins.GET("/bailian", handle(func(c *gin.Context) (any, error) {
		return gin.H{"origin": b.Origin}, nil
	}))
	admins.GET("/audit-logs", handle(func(c *gin.Context) (any, error) {
		q, err := query(c)
		if err != nil {
			return nil, err
		}
		db := b.DB.WithContext(c.Request.Context()).Model(&store.AuditLog{})
		if q.Search != "" {
			db = db.Where("action=? OR request_id=? OR resource_type=?", q.Search, q.Search, q.Search)
		}
		var total int64
		if err = db.Count(&total).Error; err != nil {
			return nil, err
		}
		rows := []store.AuditLog{}
		err = db.Order("id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&rows).Error
		return page(q, rows, total), err
	}))
}
