package user

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"go-llm-inspector/internal/store"
)

func TestUser(t *testing.T) {
	for _, p := range []string{"short", strings.Repeat("a", 73), strings.Repeat(" ", 12)} {
		if _, err := hash(p); err == nil {
			t.Fatal("password")
		}
	}
	p := strings.Repeat("x", 12)
	h, e := hash(p)
	if e != nil || h == p || bcrypt.CompareHashAndPassword([]byte(h), []byte(p)) != nil {
		t.Fatal("hash")
	}
	u := store.User{Base: store.Base{ID: 1}, Role: "admin", Status: "enabled", PasswordHash: h}
	b, _ := json.Marshal(view(u))
	if strings.Contains(string(b), h) {
		t.Fatal("hash exposed")
	}
	if protect(store.Actor{ID: 1}, u, 2, "admin", "disabled") == nil || protect(store.Actor{ID: 1}, u, 1, "user", "enabled") == nil || protect(store.Actor{ID: 1}, u, 2, "user", "enabled") != nil {
		t.Fatal("admin rules")
	}
}
