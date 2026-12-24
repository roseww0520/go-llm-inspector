package report

import (
	"bytes"
	"encoding/csv"
	"go-llm-inspector/internal/task"
	"strings"
	"testing"
	"time"
)

func TestScores(t *testing.T) {
	for _, tc := range []struct {
		states []string
		want   float64
	}{
		{nil, -1}, {[]string{"passed"}, 100}, {[]string{"failed", "failed"}, 0}, {[]string{"passed", "failed", "passed", "warning", "error", "skipped"}, 66.67},
		{[]string{"cancelled", "skipped"}, -1}, {[]string{"error", "error"}, -1},
	} {
		var rs []task.Result
		for _, st := range tc.states {
			rs = append(rs, task.Result{Status: st, Required: true})
		}
		rs = append(rs, task.Result{Category: "performance", Status: "failed"})
		s := aggregate(0, rs, nil)
		if tc.want < 0 && s.Score != nil || tc.want >= 0 && (s.Score == nil || *s.Score != tc.want) || s.AvgTTFT != nil || s.Tokens != nil {
			t.Fatal("score")
		}
	}
}
func TestMetricsCSV(t *testing.T) {
	zero := int64(0)
	x := 20
	var es []task.Execution
	for i := 1; i <= 20; i++ {
		d := int64(i)
		es = append(es, task.Execution{ModelID: 1, ModelCode: "  =cmd", ProviderName: "中文,服务", ExecutionID: string(rune(65 + i)), Attempted: true, Status: "success", Stream: true, TTFT: &zero, Duration: &d, Total: &x})
	}
	es = append(es, es[0], task.Execution{ModelID: 1, ExecutionID: "other", Attempted: true, Status: "timeout"})
	start := time.Now()
	end := start.Add(55 * time.Millisecond)
	r := Build(task.Task{Name: "@a", Total: 2, Completed: 2, StartedAt: &start, FinishedAt: &end}, []task.Result{{ModelID: 1, Name: "测试\n用例", Status: "passed"}, {ModelID: 1, Status: "warning"}}, es)
	if *r.Duration != 55 || *r.P50 != 10 || *r.P95 != 19 || *r.Tokens != 400 || *r.AvgTTFT != 0 || !r.Incomplete || r.Requests != 21 || r.Progress != 100 || *r.Coverage != 50 {
		t.Fatal("metrics")
	}
	var b bytes.Buffer
	if CSV(&b, r) != nil {
		t.Fatal("csv")
	}
	data, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff"))).ReadAll()
	if err != nil || len(data) != 3 || data[1][5] != "'  =cmd" || data[1][1] != "'@a" || data[1][7] != "测试\n用例" || data[1][4] != "中文,服务" {
		t.Fatal("escaping")
	}
}
