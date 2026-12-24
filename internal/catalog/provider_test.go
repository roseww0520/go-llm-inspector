package catalog

import (
	"encoding/json"
	"strings"
	"testing"

	"go-llm-inspector/internal/store"
)

func TestTargets(t *testing.T) {
	for _, bad := range []string{"http://example.invalid=REF", "https://u:p@example.invalid=REF", "https://example.invalid?q=REF", "https://example.invalid/#a=REF", "https://example.invalid=bad"} {
		if _, err := New(store.Repo{}, "", bad); err == nil {
			t.Fatal("bad origin")
		}
	}
	s, err := New(store.Repo{}, "http://mock:9090", "https://example.invalid=ALLOWED_REF")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, v := range []struct {
		url, ref string
		want     bool
	}{
		{s.mock, "", true}, {s.mock, "JWT_SECRET", false}, {"http://127.0.0.1:9090", "", false}, {"https://example.invalid", "JWT_SECRET", false}, {"https://example.invalid", "ALLOWED_REF", true}, {"https://example.invalid:444", "ALLOWED_REF", false},
	} {
		p := store.Provider{Protocol: "openai_compatible", BaseURL: v.url, SecretRef: v.ref}
		if s.allowed(p) != v.want {
			t.Fatal("policy")
		}
		b, _ := json.Marshal(s.provider(p))
		if v.ref != "" && strings.Contains(string(b), v.ref) {
			t.Fatal("secret ref exposed")
		}
		p.Protocol = "bad"
		if s.allowed(p) {
			t.Fatal("protocol")
		}
	}
}
