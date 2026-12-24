package config

import "testing"

func TestDefaults(t *testing.T) {
	env := map[string]string{"DB_USER": "test", "DB_PASSWORD": "test"}
	c, err := load(func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	})
	if err != nil || c.Host != "127.0.0.1" || c.DBPort != "3306" || c.Port != "8080" || c.Name != "inspector" {
		t.Fatal("unexpected defaults")
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "3306")
	t.Setenv("DB_NAME", "inspector")
	t.Setenv("DB_USER", "test")
	t.Setenv("DB_PASSWORD", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing password accepted")
	}
	t.Setenv("DB_PASSWORD", "test")
	t.Setenv("HTTP_PORT", "9090")
	if c, err := Load(); err != nil || c.Port != "9090" {
		t.Fatal("valid config rejected")
	}
	for _, p := range []string{"0", "65536", "bad"} {
		t.Setenv("DB_PORT", p)
		if _, err := Load(); err == nil {
			t.Error("invalid port accepted")
		}
	}
}
