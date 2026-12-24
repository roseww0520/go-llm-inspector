package upstream

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go-llm-inspector/internal/mock"
)

func TestGatewayTLS(t *testing.T) {
	key := rand.Text()
	for _, url := range []string{"http://localhost", "https://user@localhost", "https://localhost/", "https://localhost?x", "https://localhost:0", "https://localhost:99999"} {
		if _, err := NewGateway(Config{BaseURL: url}, key); err == nil {
			t.Fatal("invalid origin")
		}
	}
	var hits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer target.Close()
	h := mock.Handler(mock.Timing{})
	var status atomic.Int32
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Mock-Scenario") != "" {
			t.Error("auth scope")
		}
		if status.Load() == 307 {
			http.Redirect(w, r, target.URL, 307)
			return
		}
		if n := status.Load(); n != 0 {
			http.Error(w, key, int(n))
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer server.Close()
	cfg := Config{BaseURL: server.URL}
	if _, err := NewGateway(cfg, ""); err == nil {
		t.Fatal("missing key")
	}
	cl, err := NewGateway(cfg, key)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.CloseIdleConnections()
	// 仅信任本测试服务器的自签证书，保留主机名验证。
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	cl.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots}
	list, _, err := cl.Models(t.Context())
	if err != nil || len(list) != 3 {
		t.Fatal("models")
	}
	req := Request{Model: list[0].ID, Messages: []Message{{Role: "user", Content: "test"}}}
	if _, m, e := cl.Chat(t.Context(), req); e != nil || m.TTFT != nil {
		t.Fatal("chat")
	}
	if m, e := cl.Stream(t.Context(), req, func(context.Context, string) error { return nil }); e != nil || m.TTFT == nil {
		t.Fatal("stream")
	}
	for _, code := range []int32{400, 401, 403, 429, 500, 502, 307} {
		status.Store(code)
		_, m, e := cl.Chat(t.Context(), req)
		if e == nil || m.Status != int(code) || m.ErrorType != statusKind(int(code)) || strings.Contains(fmt.Sprint(e, cl), key) {
			t.Fatal("mapping or secret leakage")
		}
	}
	if hits.Load() != 0 || calls.Load() != 10 {
		t.Fatal("redirect or retry")
	}
}
