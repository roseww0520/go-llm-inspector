package auth

import (
	"testing"

	"go-llm-inspector/internal/store"
)

func TestPermission(t *testing.T) {
	u := store.User{Base: store.Base{ID: 2}, Status: "enabled", Role: "admin", TokenVersion: 4}
	a := store.Actor{ID: 2, Version: 4}
	if check(u, a) != nil {
		t.Fatal("admin rejected")
	}
	a.Version--
	if check(u, a) == nil {
		t.Fatal("stale admin")
	}
	a.Version++
	u.Status = "disabled"
	if check(u, a) == nil {
		t.Fatal("disabled admin")
	}
}
