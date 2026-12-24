package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBrowserDisconnect(t *testing.T) {
	stopped := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, firstChunk)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			close(stopped)
		case <-time.After(3 * time.Second):
			t.Error("source not cancelled")
		}
	}))
	defer source.Close()
	api := httptest.NewServer(chatRouter(t, source.URL))
	defer api.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", api.URL, strings.NewReader(streamBody))
	res, err := api.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	cancel()
	res.Body.Close()
	select {
	case <-stopped:
	case <-time.After(800 * time.Millisecond):
		t.Error("client cancellation did not reach source")
	}
}
