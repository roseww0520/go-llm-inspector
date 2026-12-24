package catalog

import (
	"crypto/rand"
	"go-llm-inspector/internal/store"
	"testing"
)

func TestBoundGateway(t *testing.T) {
	t.Setenv("NEW_API_PRIMARY_KEY", rand.Text())
	t.Setenv("NEW_API_SECONDARY_KEY", rand.Text())
	t.Setenv("DB_PASSWORD", rand.Text())
	s, err := New(store.Repo{}, "", "https://first.invalid=NEW_API_PRIMARY_KEY,https://second.invalid=NEW_API_SECONDARY_KEY,https://third.invalid=DB_PASSWORD")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := store.Provider{Enabled: true, Protocol: "openai_compatible", BaseURL: "https://first.invalid", SecretRef: "NEW_API_PRIMARY_KEY", TimeoutMS: 5000}
	first, err := s.authorized(p)
	if err != nil || first == nil {
		t.Fatal("first")
	}
	p.BaseURL = "https://second.invalid"
	if _, e := s.authorized(p); e == nil {
		t.Fatal("wrong ref")
	}
	p.SecretRef = "NEW_API_SECONDARY_KEY"
	if second, e := s.authorized(p); e != nil || second == first {
		t.Fatal("separate clients")
	}
	p.BaseURL, p.SecretRef = "https://third.invalid", "DB_PASSWORD"
	if _, e := s.authorized(p); e == nil {
		t.Fatal("non gateway secret")
	}
	p.BaseURL, p.SecretRef = s.mock, ""
	p.Enabled = false
	if _, e := s.authorized(p); e == nil {
		t.Fatal("disabled")
	}
}
