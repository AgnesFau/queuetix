package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	googleTimeout     = 10 * time.Second
	maxGoogleResponse = 64 << 10
)

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	AuthURL      string
	TokenURL     string
}

type Google struct {
	cfg    GoogleConfig
	client *http.Client
}

func NewGoogle(cfg GoogleConfig) *Google {
	if cfg.ClientID == "" {
		return nil
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://accounts.google.com/o/oauth2/v2/auth"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://oauth2.googleapis.com/token"
	}
	return &Google{cfg: cfg, client: &http.Client{Timeout: googleTimeout}}
}

func (g *Google) consentURL(state, verifier string) string {
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {g.cfg.ClientID},
		"redirect_uri":          {g.cfg.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"code_challenge":        {b64(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	return g.cfg.AuthURL + "?" + q.Encode()
}

type GoogleProfile struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

func (g *Google) exchange(ctx context.Context, code, verifier string) (GoogleProfile, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"client_id":     {g.cfg.ClientID},
		"client_secret": {g.cfg.ClientSecret},
		"redirect_uri":  {g.cfg.RedirectURL},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return GoogleProfile{}, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := g.client.Do(req)
	if err != nil {
		return GoogleProfile{}, fmt.Errorf("request google token: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	var body struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxGoogleResponse)).Decode(&body); err != nil {
		return GoogleProfile{}, fmt.Errorf("decode google token response (status %d): %w", res.StatusCode, err)
	}
	if res.StatusCode != http.StatusOK {
		return GoogleProfile{}, fmt.Errorf("google token endpoint returned %d %q", res.StatusCode, body.Error)
	}
	return g.parseIDToken(body.IDToken)
}

func (g *Google) parseIDToken(token string) (GoogleProfile, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return GoogleProfile{}, fmt.Errorf("google id token is malformed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return GoogleProfile{}, fmt.Errorf("decode google id token: %w", err)
	}
	var claims struct {
		GoogleProfile
		Issuer    string `json:"iss"`
		Audience  string `json:"aud"`
		ExpiresAt int64  `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return GoogleProfile{}, fmt.Errorf("decode google id token: %w", err)
	}
	if claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com" {
		return GoogleProfile{}, fmt.Errorf("google id token has issuer %q", claims.Issuer)
	}
	if claims.Audience != g.cfg.ClientID {
		return GoogleProfile{}, fmt.Errorf("google id token is for another client")
	}
	if time.Now().Unix() >= claims.ExpiresAt {
		return GoogleProfile{}, fmt.Errorf("google id token is expired")
	}
	if claims.Sub == "" {
		return GoogleProfile{}, fmt.Errorf("google id token has no subject")
	}
	return claims.GoogleProfile, nil
}
