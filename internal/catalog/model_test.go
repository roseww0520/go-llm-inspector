package catalog

import (
	"encoding/json"
	"strings"
	"testing"

	"go-llm-inspector/internal/store"
)

func TestPublicModel(t *testing.T) {
	m := store.Model{Code: "Example", Description: "private", ProviderID: 3, Enabled: true}
	b, _ := json.Marshal(public(m))
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "provider") || model(m).Code != "Example" {
		t.Fatal("projection")
	}
	if !valid("Mock-1") || valid(" model") || valid("") || valid(strings.Repeat("模", 129)) {
		t.Fatal("code")
	}
}
