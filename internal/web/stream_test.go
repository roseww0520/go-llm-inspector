package web

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const firstChunk = "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n"
const streamBody = "{" + validChat + `,"stream":true}`

func TestChatRealtime(t *testing.T) {
	release := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, firstChunk)
		w.(http.Flusher).Flush()
		// 客户端必须先读到首帧，上游才允许发结束帧。
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer source.Close()
	api := httptest.NewServer(chatRouter(t, source.URL))
	defer api.Close()
	client := &http.Client{Timeout: 3 * time.Second}
	res, err := client.Post(api.URL, "application/json", strings.NewReader(streamBody))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b := bufio.NewReader(res.Body)
	line, _ := b.ReadString('\n')
	data, _ := b.ReadString('\n')
	if line != "event: message\n" || !strings.Contains(data, "你好") || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("first event")
	}
	close(release)
	rest, err := io.ReadAll(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{`"finish_reason":"stop"`, `"total_tokens":null`, "event: metrics", "data: [DONE]\n\n"} {
		if !strings.Contains(string(rest), v) {
			t.Error("missing stream trailer", v)
		}
	}
}
func TestStreamErrorBoundary(t *testing.T) {
	for _, prefix := range []string{"", firstChunk} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, prefix+"data: invalid-private-error\n\n")
		}))
		r := chatRouter(t, s.URL)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(streamBody)))
		s.Close()
		if strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "[DONE]") {
			t.Fatal("unsafe error")
		}
		if prefix == "" && (w.Code != 502 || !strings.Contains(w.Header().Get("Content-Type"), "json")) {
			t.Fatal("expected JSON error")
		}
		if prefix != "" && (w.Code != 200 || !strings.Contains(w.Body.String(), "event: error")) {
			t.Fatal("expected SSE error")
		}
	}
}
