package web

import (
	"encoding/hex"
	"github.com/gin-gonic/gin"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/calllog"
	"strconv"
	"time"
)

func callLogs(group *gin.RouterGroup, s *calllog.Service, all bool) {
	scope := func(c *gin.Context) calllog.Scope {
		u := current(c)
		return calllog.Scope{ID: u.ID, Role: u.Role, All: all}
	}
	group.GET("/call-logs/:id", withID(func(c *gin.Context, id uint64) (any, error) {
		return s.Detail(c.Request.Context(), scope(c), id)
	}))
	group.GET("/call-logs", handle(func(c *gin.Context) (any, error) {
		p, err := query(c)
		if err != nil {
			return nil, err
		}
		q := calllog.Query{Page: p.Page, Size: p.Size, ProviderID: p.ProviderID, Status: c.Query("status"), RequestID: c.Query("request_id")}
		switch q.Status {
		case "", "success", "timeout", "cancelled", "failed":
		default:
			return nil, a.Bad("status 无效")
		}
		if q.RequestID != "" {
			if _, err := hex.DecodeString(q.RequestID); len(q.RequestID) != 32 || err != nil {
				return nil, a.Bad("request_id 无效")
			}
		}
		for key, dest := range map[string]*uint64{"model_id": &q.ModelID, "user_id": &q.UserID} {
			if raw, ok := c.GetQuery(key); ok {
				*dest, err = strconv.ParseUint(raw, 10, 64)
				if err != nil || *dest == 0 {
					return nil, a.Bad(key + " 无效")
				}
			}
		}
		if raw, ok := c.GetQuery("stream"); ok {
			if raw != "true" && raw != "false" {
				return nil, a.Bad("stream 无效")
			}
			v := raw == "true"
			q.Stream = &v
		}
		for key, dest := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
			if raw, ok := c.GetQuery(key); ok {
				v, err := time.Parse(time.RFC3339, raw)
				if err != nil || v.Year() < 1000 {
					return nil, a.Bad("时间格式应为 RFC3339")
				}
				*dest = v.UTC()
			}
		}
		if !q.To.IsZero() && !q.From.Before(q.To) {
			return nil, a.Bad("起止时间无效")
		}
		rows, n, err := s.List(c.Request.Context(), scope(c), q)
		return page(p, rows, n), err
	}))
}
