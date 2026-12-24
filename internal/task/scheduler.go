package task

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"time"
)

// 每个进程只允许启动一个调度器。HTTP 请求生命周期不影响后台任务。
func (s *Service) start(parent context.Context, run func(job) error) error {
	if !s.started.CompareAndSwap(false, true) {
		return errors.New("scheduler already started")
	}
	dbctx, end := context.WithTimeout(parent, 10*time.Second)
	defer end()
	if err := s.repo.recover(dbctx); err != nil {
		return errors.New("inspection recovery failed, check migrations")
	}
	ctx, cancel := context.WithCancel(parent)
	s.stop = cancel
	go s.loop(ctx, run)
	return nil
}
func (s *Service) BeginShutdown() {
	s.closing.Store(true)
	if s.stop != nil {
		s.stop()
	}
}
func (s *Service) Stop() {
	if s.stop == nil {
		return
	}
	s.closing.Store(true)
	s.stop()
	<-s.stopped
}
func (s *Service) loop(ctx context.Context, run func(job) error) {
	defer close(s.stopped)
	p := newPool(s.cfg, run)
	defer p.close()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var active []*batch
	for {
		stopping := ctx.Err() != nil
		for i := len(active) - 1; i >= 0; i-- {
			b := active[i]
			if b.active != 0 || len(b.pending) > 0 && b.ctx.Err() == nil {
				continue
			}
			if err := s.finalize(b, stopping); err != nil {
				s.log.Error("inspection finalize failed", "task_id", b.task.ID)
				if !stopping {
					continue
				}
			}
			b.cancel()
			s.mu.Lock()
			delete(s.cancels, b.task.ID)
			s.mu.Unlock()
			active = append(active[:i], active[i+1:]...)
		}
		if stopping && p.total == 0 {
			return
		}
		for len(active) < s.cfg.Tasks && ctx.Err() == nil {
			q, end := context.WithTimeout(ctx, 2*time.Second)
			b, err := s.repo.take(q)
			end()
			if err != nil {
				if ctx.Err() == nil {
					s.log.Error("inspection queue read failed")
				}
				break
			}
			if b == nil {
				break
			}
			b.ctx, b.cancel = context.WithTimeout(ctx, time.Duration(b.task.TaskTimeoutMS)*time.Millisecond)
			s.mu.Lock()
			s.cancels[b.task.ID] = b.cancel
			s.mu.Unlock()
			// 处理领取任务与注册 cancel 之间的取消竞争。
			var status string
			if s.repo.db.WithContext(ctx).Model(&Task{}).Where("id=?", b.task.ID).Select("status").Scan(&status).Error != nil {
				b.failure = "STATE_READ_FAILED"
				b.cancel()
			} else if status != "running" {
				b.cancel()
			}
			active = append(active, b)
		}
		for p.dispatch(active) {
		}
		quit := ctx.Done()
		if stopping {
			quit = nil
		}
		select {
		case <-quit:
		case <-ticker.C:
		case <-s.wake:
		case c := <-p.done:
			for _, b := range active {
				if b.task.ID == c.job.task.ID {
					p.release(b, c)
					if c.err != nil && b.ctx.Err() == nil {
						b.failure = "WORKER_FAILED"
						s.log.Error("inspection worker failed", "task_id", b.task.ID)
						b.cancel()
					}
					break
				}
			}
		}
	}
}

func terminal(state, failure string, stopping bool, err error) (string, string) {
	switch {
	case state == "cancelling":
		return "cancelled", "USER_CANCELLED"
	case stopping:
		return "interrupted", "SHUTDOWN"
	case failure != "":
		return "failed", failure
	case errors.Is(err, context.DeadlineExceeded):
		return "failed", "TASK_TIMEOUT"
	case err != nil:
		return "interrupted", "ABORTED"
	default:
		return "completed", ""
	}
}
func (s *Service) finalize(b *batch, stopping bool) error {
	ctx, end := dbDeadline()
	defer end()
	return s.repo.locked(ctx, b.task.ID, func(tx *gorm.DB, t *Task) error {
		state, reason := terminal(t.Status, b.failure, stopping, b.ctx.Err())
		if state == "completed" && t.Completed != t.Total {
			state, reason = "failed", "INCOMPLETE"
		}
		return finish(tx, t, state, reason)
	})
}
