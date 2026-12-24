package upstream

import "time"

// 0ms 是有效观测值。没有收到非空内容时 TTFT 保持 nil。
func (m *Metrics) firstContent() {
	if m.TTFT == nil {
		ms := time.Since(m.StartedAt).Milliseconds()
		m.TTFT = &ms
	}
}
