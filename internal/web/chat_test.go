package web

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/calllog"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/chat"
	"go-llm-inspector/internal/mock"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/upstream"
	"go-llm-inspector/internal/user"
)

type discardLogs struct{}

func (discardLogs) Save(context.Context, calllog.Record) {}

type localRoute struct{ client upstream.Client }

func (r localRoute) Resolve(ctx context.Context, id uint64) (catalog.Route, error) {
	if id != 1 {
		return catalog.Route{}, a.Missing
	}
	return catalog.Route{Model: store.Model{Code: "mock-gpt", SupportStream: true, MaxOutputTokens: 512}, Client: r.client, Timeout: time.Second}, nil
}
func chatRouter(t *testing.T, url string) *gin.Engine {
	t.Helper()
	cl, e := upstream.NewMock(upstream.Config{BaseURL: url})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(cl.CloseIdleConnections)
	r := gin.New()
	r.POST("/", requestID, func(c *gin.Context) { c.Set("user", user.View{ID: 1}) }, conversation(chat.New(localRoute{cl}, discardLogs{})))
	return r
}

const validChat = `"model_id":1,"messages":[{"role":"system","content":"test"},{"role":"user","content":"你好"}]`

func TestChatJSON(t *testing.T) {
	mockServer := httptest.NewServer(mock.Handler(mock.Timing{}))
	defer mockServer.Close()
	r := chatRouter(t, mockServer.URL)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{validChat + `,"temperature":0,"max_tokens":1`, 200},
		{validChat + `,"max_tokens":0`, 400}, {validChat + `,"max_tokens":513`, 400},
		{validChat + `,"timeout_ms":0`, 400}, {validChat + `,"temperature":2.1`, 400},
		{validChat + `,"base_url":"http://localhost"`, 400}, {validChat + `,"api_key":"forbidden"`, 400},
		{validChat + `,"model":"other"`, 400}, {strings.Replace(validChat, "user", "tool", 1), 400},
		{strings.Replace(validChat, "你好", " ", 1), 400}, {strings.Replace(validChat, "你好", strings.Repeat("a", 65536), 1), 400},
		{strings.Replace(validChat, ":1", ":2", 1), 404}, {`"model_id":1,"messages":[]`, 400},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader("{"+tc.body+"}")))
		if w.Code != tc.status {
			t.Errorf("got %d want %d", w.Code, tc.status)
		}
		if tc.status == 200 {
			var v struct{ Data chat.Result }
			if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Data.Content == "" || v.Data.Model != "mock-gpt" || v.Data.Metrics.TTFT != nil || v.Data.Usage.Total == nil {
				t.Error("chat response")
			}
		}
	}
}
