package task

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"time"
)

type repository struct{ db *gorm.DB }

func owned(db *gorm.DB, user uint64, all bool) *gorm.DB {
	if !all {
		return db.Where("user_id=?", user)
	}
	return db
}
func (r repository) locked(ctx context.Context, id uint64, fn func(*gorm.DB, *Task) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t Task
		if err := tx.Clauses(lock).First(&t, id).Error; err != nil {
			return err
		}
		return fn(tx, &t)
	})
}
func utc() *time.Time { n := time.Now().UTC(); return &n }

// 持有任务行锁的事务内按检测结果重算，避免多个 Worker 用旧值覆盖新值。
func recount(tx *gorm.DB, t *Task) error {
	var counts []struct {
		Status string
		N      int
	}
	if err := tx.Model(&Result{}).Select("status, COUNT(*) AS n").Where("task_id=?", t.ID).Group("status").Scan(&counts).Error; err != nil {
		return err
	}
	by := map[string]int{}
	for _, v := range counts {
		by[v.Status] = v.N
	}
	t.Passed, t.Failed, t.Warnings = by["passed"], by["failed"], by["warning"]
	t.Skipped, t.Cancelled, t.Errors = by["skipped"], by["cancelled"], by["error"]
	t.Completed = t.Passed + t.Failed + t.Warnings + t.Skipped + t.Cancelled + t.Errors
	return tx.Save(t).Error
}

func finish(tx *gorm.DB, t *Task, status, reason string) error {
	now := utc()
	if status != "completed" {
		state, summary := "error", "任务未能完成"
		if status == "cancelled" {
			state, summary = "cancelled", "任务已取消"
		}
		cond := "task_id=? AND status IN ('pending','running')"
		if err := tx.Model(&Execution{}).Where(cond, t.ID).Updates(map[string]any{"status": state, "error_code": reason, "finished_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&Result{}).Where(cond, t.ID).Updates(map[string]any{"status": state, "reason_code": reason, "actual_summary": summary, "finished_at": now}).Error; err != nil {
			return err
		}
	}
	t.Status, t.ErrorCode, t.FinishedAt = status, reason, now
	if err := recount(tx, t); err != nil {
		return err
	}
	if t.Total != t.Completed {
		return errors.New("inconsistent task counts")
	}
	return nil
}
func (r repository) recover(ctx context.Context) error {
	var ids []uint64
	if err := r.db.WithContext(ctx).Model(&Task{}).Where("status IN ('running','cancelling')").Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := r.locked(ctx, id, func(tx *gorm.DB, t *Task) error { return finish(tx, t, "interrupted", "SERVER_RESTART") }); err != nil {
			return err
		}
	}
	return nil
}
func (r repository) take(ctx context.Context) (*batch, error) {
	b := &batch{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(lock).Where("status='queued'").Order("id").First(&b.task).Error; err != nil {
			return err
		}
		b.task.Status, b.task.StartedAt = "running", utc()
		if err := tx.Save(&b.task).Error; err != nil {
			return err
		}
		return tx.Where("task_id=? AND status='pending'", b.task.ID).Order("id").Find(&b.pending).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return b, err
}
func (r repository) claim(ctx context.Context, e *Execution) ([]Result, error) {
	var rows []Result
	err := r.locked(ctx, e.TaskID, func(tx *gorm.DB, t *Task) error {
		if t.Status != "running" {
			return nil
		}
		now := utc()
		q := tx.Model(e).Where("status='pending'").Updates(map[string]any{"status": "running", "started_at": now})
		if q.Error != nil || q.RowsAffected == 0 {
			return q.Error
		}
		if err := tx.Model(&Result{}).Where("execution_id=?", e.ExecutionID).Updates(map[string]any{"status": "running", "started_at": now}).Error; err != nil {
			return err
		}
		return tx.Where("execution_id=?", e.ExecutionID).Find(&rows).Error
	})
	return rows, err
}
func (r repository) save(e Execution, rows []Result) error {
	ctx, cancel := dbDeadline()
	defer cancel()
	return r.locked(ctx, e.TaskID, func(tx *gorm.DB, t *Task) error {
		if t.Status != "running" && t.Status != "cancelling" {
			return nil
		}
		if err := tx.Save(&e).Error; err != nil {
			return err
		}
		for i := range rows {
			if err := tx.Save(&rows[i]).Error; err != nil {
				return err
			}
		}
		return recount(tx, t)
	})
}
