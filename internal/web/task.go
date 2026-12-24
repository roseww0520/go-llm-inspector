package web

import (
	"bytes"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/report"
	"go-llm-inspector/internal/task"
)

func taskFilter(c *gin.Context, all bool) (task.Filter, error) {
	p, err := query(c)
	if err != nil {
		return task.Filter{}, err
	}
	q := task.Filter{Page: p.Page, Size: p.Size, Status: c.Query("status"), Keyword: c.Query("keyword"), Category: c.Query("category"), Code: c.Query("case_code"), Provider: p.ProviderID}
	if len(q.Keyword) > 512 {
		return q, a.Bad("关键词过长")
	}
	for key, dst := range map[string]*uint64{"model_id": &q.Model, "user_id": &q.User} {
		if v, ok := c.GetQuery(key); ok {
			if key == "user_id" && !all {
				return q, a.Forbidden
			}
			*dst, err = strconv.ParseUint(v, 10, 64)
			if err != nil || *dst == 0 {
				return q, a.Bad("无效 ID")
			}
		}
	}
	for key, dst := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
		if v, ok := c.GetQuery(key); ok {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil || t.Year() < 1000 {
				return q, a.Bad("请使用 RFC3339 时间")
			}
			*dst = t.UTC()
		}
	}
	if !q.To.IsZero() && !q.From.Before(q.To) {
		return q, a.Bad("时间范围无效")
	}
	return q, nil
}
func taskPage(q task.Filter, rows any, n int64) any {
	return gin.H{"items": rows, "total": n, "page": q.Page, "page_size": q.Size}
}

func inspections(normal, admins *gin.RouterGroup, s *task.Service) {
	normal.GET("/inspection-cases", handle(func(c *gin.Context) (any, error) {
		p, err := query(c)
		if err != nil {
			return nil, err
		}
		return s.Cases(c.Query("category"), c.Query("keyword"), p.Enabled), nil
	}))
	normal.POST("/tasks/preview", handle(func(c *gin.Context) (any, error) {
		in, err := body[task.Input](c)
		if err != nil {
			return nil, err
		}
		return s.Preview(c.Request.Context(), in, current(c).ID)
	}))
	normal.POST("/tasks", func(c *gin.Context) {
		in, err := body[task.Input](c)
		if err != nil {
			fail(c, err)
			return
		}
		if len(c.Request.Header.Values("Idempotency-Key")) > 1 {
			fail(c, a.Bad("重复幂等键"))
			return
		}
		t, err := s.Create(c.Request.Context(), actor(c), in, c.GetHeader("Idempotency-Key"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(202, gin.H{"code": 0, "message": "success", "request_id": c.GetString("rid"), "data": gin.H{"task_id": t.ID, "task_no": t.TaskNo, "status": t.Status, "total_count": t.Total, "estimated_requests": t.Estimated}})
	})
	for all, g := range map[bool]*gin.RouterGroup{false: normal, true: admins} {
		g.GET("/tasks", handle(func(c *gin.Context) (any, error) {
			q, err := taskFilter(c, all)
			if err != nil {
				return nil, err
			}
			rows, n, err := s.List(c.Request.Context(), current(c).ID, all, q)
			return taskPage(q, rows, n), err
		}))
		g.GET("/tasks/:id", withID(func(c *gin.Context, id uint64) (any, error) {
			return s.Get(c.Request.Context(), current(c).ID, all, id)
		}))
		g.POST("/tasks/:id/cancel", withID(func(c *gin.Context, id uint64) (any, error) { return s.Cancel(c.Request.Context(), actor(c), all, id) }))
		g.GET("/tasks/:id/report", withID(func(c *gin.Context, id uint64) (any, error) { return taskReport(c, s, all, id) }))
	}
	normal.GET("/tasks/:id/progress", withID(func(c *gin.Context, id uint64) (any, error) {
		t, err := s.Get(c.Request.Context(), current(c).ID, false, id)
		return struct {
			task.Task
			TaskID   uint64  `json:"task_id"`
			Progress float64 `json:"progress"`
		}{t, id, report.Progress(t)}, err
	}))
	normal.GET("/tasks/:id/results", withID(func(c *gin.Context, id uint64) (any, error) {
		q, err := taskFilter(c, false)
		if err != nil {
			return nil, err
		}
		rows, n, err := s.Results(c.Request.Context(), current(c).ID, id, q)
		return taskPage(q, rows, n), err
	}))
	normal.GET("/tasks/:id/results/:result_id", withID(func(c *gin.Context, id uint64) (any, error) {
		rid, err := strconv.ParseUint(c.Param("result_id"), 10, 64)
		if err != nil || rid == 0 {
			return nil, a.Bad("无效结果 ID")
		}
		return s.Result(c.Request.Context(), current(c).ID, id, rid)
	}))
	normal.GET("/tasks/:id/comparison", withID(func(c *gin.Context, id uint64) (any, error) {
		r, err := taskReport(c, s, false, id)
		return gin.H{"provisional": r.Provisional, "models": r.Models}, err
	}))
	normal.GET("/tasks/:id/export", func(c *gin.Context) {
		n, err := id(c)
		if err != nil {
			fail(c, err)
			return
		}
		format := c.DefaultQuery("format", "json")
		if format != "json" && format != "csv" {
			fail(c, a.Bad("导出格式无效"))
			return
		}
		r, err := taskReport(c, s, false, n)
		if err != nil {
			fail(c, err)
			return
		}
		c.Header("Content-Disposition", "attachment; filename=inspection-"+strconv.FormatUint(n, 10)+"."+format)
		if format == "json" {
			c.JSON(200, r)
			return
		}
		var data bytes.Buffer
		if report.CSV(&data, r) != nil {
			fail(c, a.Internal)
			return
		}
		c.Data(200, "text/csv; charset=utf-8", data.Bytes())
	})
}
func taskReport(c *gin.Context, s *task.Service, all bool, id uint64) (report.Report, error) {
	t, rows, es, err := s.Snapshot(c.Request.Context(), current(c).ID, all, id)
	if err != nil {
		return report.Report{}, err
	}
	return report.Build(t, rows, es), nil
}
