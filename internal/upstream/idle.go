package upstream

import (
	"context"
	"io"
	"time"
)

// 只在等待下一批上游字节时计时。下游背压由写期限和调用总期限约束。
type idleReader struct {
	body   io.Reader
	idle   time.Duration
	timer  *time.Timer
	cancel context.CancelCauseFunc
}

func (r *idleReader) Read(p []byte) (int, error) {
	if r.timer == nil {
		r.timer = time.AfterFunc(r.idle, func() { r.cancel(context.DeadlineExceeded) })
	} else {
		r.timer.Reset(r.idle)
	}
	n, err := r.body.Read(p)
	if !r.timer.Stop() {
		r.cancel(context.DeadlineExceeded)
		return 0, context.DeadlineExceeded
	}
	return n, err
}
