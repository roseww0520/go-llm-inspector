package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type object = map[string]any

var models = []string{"mock-gpt", "mock-deepseek", "mock-qwen"}

type request struct {
	Model       string                           `json:"model"`
	Messages    []struct{ Role, Content string } `json:"messages"`
	Stream      bool                             `json:"stream"`
	Temperature *float64                         `json:"temperature"`
	MaxTokens   *int                             `json:"max_tokens"`
	Options     struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

func Handler(t Timing) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, object{"status": "ok"}) })
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		var data []object
		for _, id := range models {
			data = append(data, object{"id": id, "object": "model", "created": 1700000000, "owned_by": "mock"})
		}
		writeJSON(w, 200, object{"object": "list", "data": data})
	})
	mux.HandleFunc("POST /v1/chat/completions", t.chat)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v object) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int) {
	writeJSON(w, status, object{"error": object{"message": http.StatusText(status), "code": status}})
}

// 每次等待都可被请求取消，断开连接时不必等完整个模拟延迟。
func wait(ctx context.Context, d time.Duration) bool {
	if d == 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

func (t Timing) chat(w http.ResponseWriter, r *http.Request) {
	var req request
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || json.Unmarshal(body, &req) != nil || !slices.Contains(models, req.Model) || len(req.Messages) == 0 ||
		(req.MaxTokens != nil && *req.MaxTokens < 1) || (req.Temperature != nil && (*req.Temperature < 0 || *req.Temperature > 2)) {
		fail(w, 400)
		return
	}
	scenario := r.Header.Get("X-Mock-Scenario")
	switch scenario {
	case "", "normal", "missing_usage", "missing_choices":
	case "slow":
		t.First = t.Slow
	case "timeout":
		if wait(r.Context(), t.Timeout) {
			fail(w, 504)
		}
		return
	case "unauthorized":
		fail(w, 401)
		return
	case "rate_limit":
		fail(w, 429)
		return
	case "server_error":
		fail(w, 500)
		return
	case "invalid_json":
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, "{")
		return
	case "broken_sse", "missing_done", "disconnect":
		if !req.Stream {
			fail(w, 400)
			return
		}
	default:
		fail(w, 400)
		return
	}

	// 每个片段算一个模拟 token，不依赖输入文本或真实分词器。
	parts := []string{"你好", "，我是", "本地模型", "。"}
	finish := "stop"
	if req.MaxTokens != nil && *req.MaxTokens < len(parts) {
		parts = parts[:*req.MaxTokens]
		finish = "length"
	}
	usage := object{"prompt_tokens": 3, "completion_tokens": len(parts), "total_tokens": 3 + len(parts)}
	out := object{"id": "chatcmpl-mock", "created": 1700000000, "model": req.Model, "object": "chat.completion"}
	if !req.Stream {
		if !wait(r.Context(), t.First) {
			return
		}
		if scenario != "missing_choices" {
			out["choices"] = []object{{"index": 0, "message": object{"role": "assistant", "content": strings.Join(parts, "")}, "finish_reason": finish}}
		}
		if scenario != "missing_usage" {
			out["usage"] = usage
		}
		writeJSON(w, 200, out)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)
	send := func(data string) bool {
		if r.Context().Err() != nil {
			return false
		}
		_, err := fmt.Fprintf(w, "data: %s\n\n", data)
		return err == nil && rc.Flush() == nil
	}
	out["object"] = "chat.completion.chunk"
	chunk := func(delta object, reason any) bool {
		if scenario != "missing_choices" {
			out["choices"] = []object{{"index": 0, "delta": delta, "finish_reason": reason}}
		}
		b, _ := json.Marshal(out)
		return send(string(b))
	}
	if !chunk(object{"role": "assistant", "content": ""}, nil) {
		return
	}
	if scenario == "broken_sse" {
		send("{")
		return
	}
	for i, part := range parts {
		delay := t.Interval
		if i == 0 {
			delay = t.First
		}
		if !wait(r.Context(), delay) || !chunk(object{"content": part}, nil) {
			return
		}
		if scenario == "disconnect" {
			// net/http 专用哨兵会中止传输，不输出 panic 堆栈。
			panic(http.ErrAbortHandler)
		}
	}
	if !chunk(object{}, finish) {
		return
	}
	if req.Options.IncludeUsage && scenario != "missing_usage" {
		out["choices"] = []object{}
		out["usage"] = usage
		b, _ := json.Marshal(out)
		if !send(string(b)) {
			return
		}
	}
	if scenario != "missing_done" {
		send("[DONE]")
	}
}
