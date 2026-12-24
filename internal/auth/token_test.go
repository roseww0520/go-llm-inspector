package auth

import (
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func key() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }

func TestTokens(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatal("missing secret")
	}
	if _, err := New(key(), "0s"); err == nil {
		t.Fatal("ttl")
	}
	s, _ := New(key(), "")
	raw, ttl, err := s.Issue(2, 1, "user")
	if err != nil || ttl != 7200 {
		t.Fatal("issue")
	}
	id, v, role, err := s.Verify(raw)
	if err != nil || id != 2 || v != 1 || role != "user" {
		t.Fatal("verify")
	}
	other, _ := New(key(), "")
	if _, _, _, err := other.Verify(raw); err == nil {
		t.Fatal("wrong key")
	}
	for _, field := range []string{"iss", "aud", "exp", "iat", "jti", "sub", "role", "token_version", "expired", "algorithm"} {
		t.Run(field, func(t *testing.T) {
			c := jwt.MapClaims{}
			_, _, e := jwt.NewParser().ParseUnverified(raw, c)
			if e != nil {
				t.Fatal(e)
			}
			delete(c, field)
			if field == "expired" {
				c["exp"] = time.Now().Add(-time.Minute).Unix()
			}
			method := jwt.SigningMethodHS256
			if field == "algorithm" {
				method = jwt.SigningMethodHS512
			}
			bad, _ := jwt.NewWithClaims(method, c).SignedString(s.key)
			if _, _, _, err := s.Verify(bad); err == nil {
				t.Fatal("accepted invalid claims")
			}
		})
	}
}
