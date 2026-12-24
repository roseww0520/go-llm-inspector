package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	a "go-llm-inspector/internal/apperror"
)

const issuer = "go-llm-inspector"
const audience = "inspector-api"

type Tokens struct {
	key []byte
	ttl time.Duration
}

type claims struct {
	jwt.RegisteredClaims
	Role    string `json:"role"`
	Version uint64 `json:"token_version"`
}

func New(secret, ttl string) (*Tokens, error) {
	key, err := hex.DecodeString(secret)
	if err != nil || len(key) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 random bytes encoded as hex")
	}
	if ttl == "" {
		ttl = "2h"
	}
	d, err := time.ParseDuration(ttl)
	if err != nil || d < time.Second || d > 24*time.Hour {
		return nil, errors.New("invalid JWT_TTL")
	}
	return &Tokens{key, d}, nil
}

func (t *Tokens) Issue(id, version uint64, role string) (string, int64, error) {
	now := time.Now()
	b := make([]byte, 16)
	rand.Read(b)
	c := claims{Role: role, Version: version, RegisteredClaims: jwt.RegisteredClaims{
		Subject: strconv.FormatUint(id, 10), Issuer: issuer, Audience: jwt.ClaimStrings{audience}, ID: hex.EncodeToString(b),
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
	}}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.key)
	return s, int64(t.ttl / time.Second), err
}

func (t *Tokens) Verify(raw string) (uint64, uint64, string, error) {
	if len(raw) > 4096 {
		return 0, 0, "", a.Unauthorized
	}
	var c claims
	token, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithStrictDecoding())
	id, e := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || !token.Valid || e != nil || id == 0 || len(c.ID) != 32 || c.IssuedAt == nil || c.ExpiresAt == nil || len(c.Audience) != 1 || c.Version == 0 || (c.Role != "admin" && c.Role != "user") || !c.ExpiresAt.After(c.IssuedAt.Time) || c.ExpiresAt.Sub(c.IssuedAt.Time) > t.ttl+time.Second {
		return 0, 0, "", a.Unauthorized
	}
	return id, c.Version, c.Role, nil
}
