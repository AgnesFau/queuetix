package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestTokenVerify(t *testing.T) {
	issuedAt := time.Unix(1_800_000_000, 0)
	issuer := NewTokenIssuer(testSecret)
	issuer.now = func() time.Time { return issuedAt }
	token, err := issuer.Issue("user-1", "admin")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	parts := strings.Split(token, ".")
	forged := b64([]byte(`{"sub":"user-2","role":"admin","exp":9999999999}`))
	noneHeader := b64([]byte(`{"alg":"none","typ":"JWT"}`))
	noSubject := jwtHeader + "." + b64([]byte(`{"exp":9999999999}`))

	tests := []struct {
		name    string
		secret  string
		at      time.Time
		token   string
		wantErr error
	}{
		{"valid", testSecret, issuedAt, token, nil},
		{"valid just before expiry", testSecret, issuedAt.Add(AccessTokenTTL - time.Second), token, nil},
		{"expired", testSecret, issuedAt.Add(AccessTokenTTL), token, ErrTokenExpired},
		{"wrong secret", strings.Repeat("x", 32), issuedAt, token, ErrTokenInvalid},
		{"forged payload", testSecret, issuedAt, parts[0] + "." + forged + "." + parts[2], ErrTokenInvalid},
		{"alg none", testSecret, issuedAt, noneHeader + "." + forged + ".", ErrTokenInvalid},
		{"missing signature", testSecret, issuedAt, parts[0] + "." + parts[1], ErrTokenInvalid},
		{"signed without subject", testSecret, issuedAt, noSubject + "." + b64(issuer.sign(noSubject)), ErrTokenInvalid},
		{"empty", testSecret, issuedAt, "", ErrTokenInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verifier := NewTokenIssuer(tt.secret)
			verifier.now = func() time.Time { return tt.at }

			claims, err := verifier.Verify(tt.token)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && (claims.UserID != "user-1" || claims.Role != "admin") {
				t.Fatalf("claims = %+v", claims)
			}
		})
	}
}
