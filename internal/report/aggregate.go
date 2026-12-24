package report

import (
	"math"
	"slices"
	"time"

	"go-llm-inspector/internal/task"
)

type Stats struct {
	Total           int      `json:"total_count"`
	Completed       int      `json:"completed_count"`
	Passed          int      `json:"passed_count"`
	Failed          int      `json:"failed_count"`
	Warnings        int      `json:"warning_count"`
	Errors          int      `json:"error_count"`
	Skipped         int      `json:"skipped_count"`
	Cancelled       int      `json:"cancelled_count"`
	Score           *float64 `json:"compatibility_score"`
	Coverage        *float64 `json:"coverage_rate"`
	Success         *float64 `json:"execution_success_rate"`
	RequiredMissing int      `json:"required_unverified"`
	RequiredFailed  int      `json:"required_failed"`
	ProtocolCases   int      `json:"protocol_count"`
	Judged          int      `json:"judged_count"`
	Partial         bool     `json:"limited_coverage"`
	Requests        int      `json:"actual_request_count"`
	Successful      int      `json:"successful_requests"`
	TTFTCount       int      `json:"ttft_samples"`
	AvgTTFT         *float64 `json:"avg_ttft_ms"`
	MinTTFT         *int64   `json:"min_ttft_ms"`
	MaxTTFT         *int64   `json:"max_ttft_ms"`
	Samples         int      `json:"duration_samples"`
	Avg             *float64 `json:"avg_duration_ms"`
	P50             *int64   `json:"p50_ms"`
	P95             *int64   `json:"p95_ms"`
	Few             bool     `json:"small_sample"`
	Prompt          *int64   `json:"total_prompt_tokens"`
	Completion      *int64   `json:"total_completion_tokens"`
	Tokens          *int64   `json:"total_tokens"`
	Incomplete      bool     `json:"usage_incomplete"`
	Unknown         int      `json:"uncertain_requests"`
}
type Model struct {
	ModelID      uint64 `json:"model_id"`
	ProviderID   uint64 `json:"provider_id"`
	ModelCode    string `json:"model_code"`
	ModelName    string `json:"model_name"`
	ProviderName string `json:"provider_name"`
	Stats
	Issues []task.Result `json:"issues"`
}
type Report struct {
	TaskID      uint64     `json:"task_id"`
	No          string     `json:"task_no"`
	Name        string     `json:"task_name"`
	Status      string     `json:"status"`
	ErrorCode   string     `json:"error_code"`
	Provisional bool       `json:"provisional"`
	TotalModels int        `json:"total_models"`
	Cases       int        `json:"total_cases"`
	Progress    float64    `json:"progress"`
	Started     *time.Time `json:"started_at"`
	Finished    *time.Time `json:"finished_at"`
	Duration    *int64     `json:"duration_ms"`
	Stats
	Models     []Model          `json:"models"`
	Executions []task.Execution `json:"executions"`
	Results    []task.Result    `json:"results"`
}

func ratio(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	v := math.Round(10000*float64(n)/float64(d)) / 100
	return &v
}
func Progress(t task.Task) float64 {
	if v := ratio(t.Completed, t.Total); v != nil {
		return *v
	}
	return 0
}
func avg(xs []int64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	var sum float64
	for _, v := range xs {
		sum += float64(v)
	}
	x := math.Round(100*sum/float64(len(xs))) / 100
	return &x
}
func sum(dst **int64, x *int) bool {
	if x == nil {
		return false
	}
	if *dst == nil {
		*dst = new(int64)
	}
	if int64(*x) > math.MaxInt64-**dst {
		return false
	}
	**dst += int64(*x)
	return true
}
func aggregate(id uint64, rs []task.Result, es []task.Execution) Stats {
	var s Stats
	passed := 0
	for _, r := range rs {
		if id != 0 && id != r.ModelID {
			continue
		}
		s.Total++
		switch r.Status {
		case "passed":
			s.Passed++
		case "failed":
			s.Failed++
		case "warning":
			s.Warnings++
		case "cancelled":
			s.Cancelled++
		case "error":
			s.Errors++
		case "skipped":
			s.Skipped++
		default:
		}
		if r.Category == "performance" {
			continue
		}
		s.ProtocolCases++
		switch r.Status {
		case "passed":
			passed++
			s.Judged++
		case "failed":
			s.Judged++
			if r.Required {
				s.RequiredFailed++
			}
		default:
			if r.Required {
				s.RequiredMissing++
			}
		}
	}
	s.Completed = s.Passed + s.Failed + s.Warnings + s.Errors + s.Skipped + s.Cancelled
	s.Score = ratio(passed, s.Judged)
	s.Coverage = ratio(s.Judged, s.ProtocolCases)
	s.Partial = s.Judged < s.ProtocolCases || s.Judged < 2
	var ttft, durations []int64
	seen := map[string]bool{}
	for _, e := range es {
		if id != 0 && e.ModelID != id || seen[e.ExecutionID] {
			continue
		}
		seen[e.ExecutionID] = true
		if !e.Attempted {
			if e.StartedAt != nil && e.Status != "skipped" {
				s.Unknown++
				s.Incomplete = true
			}
			continue
		}
		s.Requests++
		if e.Kind != "models" {
			p, c, t := sum(&s.Prompt, e.Prompt), sum(&s.Completion, e.Completion), sum(&s.Tokens, e.Total)
			if !p || !c || !t {
				s.Incomplete = true
			}
		}
		if e.Status != "success" {
			continue
		}
		s.Successful++
		if e.Duration != nil {
			durations = append(durations, *e.Duration)
		}
		if e.Stream && e.TTFT != nil {
			ttft = append(ttft, *e.TTFT)
		}
	}
	s.Success = ratio(s.Successful, s.Requests)
	s.Samples, s.TTFTCount = len(durations), len(ttft)
	s.Few = s.Samples < 20
	s.Avg, s.AvgTTFT = avg(durations), avg(ttft)
	if n := len(durations); n > 0 {
		slices.Sort(durations)
		s.P50 = &durations[(50*n-1)/100]
		s.P95 = &durations[(95*n-1)/100]
	}
	if n := len(ttft); n > 0 {
		slices.Sort(ttft)
		s.MinTTFT = &ttft[0]
		s.MaxTTFT = &ttft[n-1]
	}
	return s
}
func Build(t task.Task, rs []task.Result, es []task.Execution) Report {
	out := Report{TaskID: t.ID, No: t.TaskNo, Name: t.Name, Status: t.Status, ErrorCode: t.ErrorCode, Provisional: t.FinishedAt == nil, Progress: Progress(t), Started: t.StartedAt, Finished: t.FinishedAt, Stats: aggregate(0, rs, es), Executions: es, Results: rs, Models: []Model{}}
	if t.StartedAt != nil {
		end := time.Now()
		if t.FinishedAt != nil {
			end = *t.FinishedAt
		}
		d := max(int64(0), end.Sub(*t.StartedAt).Milliseconds())
		out.Duration = &d
	}
	codes := map[string]bool{}
	for _, r := range rs {
		codes[r.Code] = true
	}
	out.Cases = len(codes)
	seen := map[uint64]bool{}
	for _, e := range es {
		if seen[e.ModelID] {
			continue
		}
		seen[e.ModelID] = true
		m := Model{ModelID: e.ModelID, ProviderID: e.ProviderID, ModelCode: e.ModelCode, ModelName: e.ModelName, ProviderName: e.ProviderName, Stats: aggregate(e.ModelID, rs, es), Issues: []task.Result{}}
		for _, r := range rs {
			if r.ModelID == e.ModelID && (r.Status == "error" || r.Status == "failed" || r.Status == "warning" || r.Status == "skipped") {
				m.Issues = append(m.Issues, r)
			}
		}
		out.Models = append(out.Models, m)
		out.Partial = out.Partial || m.Partial
	}
	out.TotalModels = len(out.Models)
	return out
}
