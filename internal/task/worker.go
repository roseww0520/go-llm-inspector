package task

import (
	"context"
	"errors"
	"sync"
)

// 只有调度循环修改配额与待发送队列，Worker 收到的是值快照。
type batch struct {
	task    Task
	ctx     context.Context
	cancel  context.CancelFunc
	pending []Execution
	active  int
	failure string
}
type job struct {
	ctx  context.Context
	task Task
	exec Execution
}
type completion struct {
	job job
	err error
}
type pool struct {
	cfg              Config
	jobs             chan job
	done             chan completion
	wg               sync.WaitGroup
	total            int
	users, providers map[uint64]int
	cursor           int
}

func newPool(c Config, run func(job) error) *pool {
	p := &pool{cfg: c, jobs: make(chan job, c.Queue), done: make(chan completion, c.Workers), users: map[uint64]int{}, providers: map[uint64]int{}}
	for range c.Workers {
		p.wg.Go(func() {
			for j := range p.jobs {
				p.done <- completion{j, guarded(run, j)}
			}
		})
	}
	return p
}
func guarded(run func(job) error, j job) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("worker panic")
		}
	}()
	if j.ctx.Err() != nil {
		return nil
	}
	return run(j)
}

// 必须在所有在途任务回收后，由唯一生产者关闭。
func (p *pool) close() { close(p.jobs); p.wg.Wait() }

func (p *pool) release(b *batch, c completion) {
	p.total--
	b.active--
	p.users[b.task.UserID]--
	if p.users[b.task.UserID] == 0 {
		delete(p.users, b.task.UserID)
	}
	id := c.job.exec.ProviderID
	p.providers[id]--
	if p.providers[id] == 0 {
		delete(p.providers, id)
	}
}

// 每次轮转只给一个任务分配一个空闲 Worker。队列满时保留原位置。
func (p *pool) dispatch(tasks []*batch) bool {
	if p.total >= min(p.cfg.Workers, p.cfg.Global) {
		return false
	}
	for range tasks {
		i := p.cursor % len(tasks)
		p.cursor = (i + 1) % len(tasks)
		b := tasks[i]
		if b.ctx.Err() != nil || b.active >= b.task.Concurrency || p.users[b.task.UserID] >= p.cfg.PerUser {
			continue
		}
		for k, e := range b.pending {
			if p.providers[e.ProviderID] >= p.cfg.PerProvider {
				continue
			}
			select {
			case p.jobs <- job{b.ctx, b.task, e}:
				b.active++
				p.total++
				p.users[b.task.UserID]++
				p.providers[e.ProviderID]++
				b.pending = append(b.pending[:k], b.pending[k+1:]...)
				return true
			default:
				return false
			}
		}
	}
	return false
}
