package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const (
	maxEmailLen = 254
	maxNameLen  = 100
)

var (
	errEmailTaken         = apierr.New(http.StatusConflict, "email_taken", "email is already registered")
	errInvalidCredentials = apierr.New(http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
)

type Service struct {
	repo      *Repo
	tokens    *TokenIssuer
	dummyHash string
}

func NewService(repo *Repo, tokens *TokenIssuer) (*Service, error) {
	dummy, err := HashPassword(randomToken())
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, tokens: tokens, dummyHash: dummy}, nil
}

type Session struct {
	User         User
	AccessToken  string
	RefreshToken string
}

type RegisterInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return User{}, err
	}
	name, err := normalizeName(in.Name)
	if err != nil {
		return User{}, err
	}
	if err := validatePassword(in.Password); err != nil {
		return User{}, err
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	user, err := s.repo.CreateUser(ctx, email, name, hash)
	if errors.Is(err, errDuplicateUser) {
		return User{}, errEmailTaken
	}
	return user, err
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) Login(ctx context.Context, in LoginInput) (Session, error) {
	user, err := s.repo.UserByEmail(ctx, loginEmail(in.Email))
	if err != nil && !errors.Is(err, errUserNotFound) {
		return Session{}, err
	}

	hash := s.dummyHash
	hasPassword := err == nil && user.PasswordHash != nil
	if hasPassword {
		hash = *user.PasswordHash
	}
	err = VerifyPassword(hash, in.Password)
	if errors.Is(err, ErrPasswordMismatch) || (err == nil && !hasPassword) {
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}

	refresh := randomToken()
	err = s.repo.CreatePasswordSession(ctx, user.ID, hash, hashRefreshToken(refresh), time.Now().Add(RefreshTokenTTL))
	if errors.Is(err, errUserChanged) {
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	return s.newSession(user, refresh)
}

func (s *Service) LoginWithGoogle(ctx context.Context, profile GoogleProfile) (Session, error) {
	email, err := normalizeEmail(profile.Email)
	if err != nil {
		return Session{}, err
	}
	profile.Email = email
	profile.Name = googleName(profile)

	refresh := randomToken()
	hash, expiresAt := hashRefreshToken(refresh), time.Now().Add(RefreshTokenTTL)
	user, err := s.repo.CreateGoogleSession(ctx, profile, hash, expiresAt)
	if errors.Is(err, errDuplicateUser) {
		user, err = s.repo.CreateGoogleSession(ctx, profile, hash, expiresAt)
	}
	if err != nil {
		return Session{}, err
	}
	return s.newSession(user, refresh)
}

func googleName(profile GoogleProfile) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, profile.Name))
	if name == "" {
		name, _, _ = strings.Cut(profile.Email, "@")
	}
	if runes := []rune(name); len(runes) > maxNameLen {
		name = strings.TrimSpace(string(runes[:maxNameLen]))
	}
	return name
}

func (s *Service) Refresh(ctx context.Context, token string) (Session, error) {
	refresh := randomToken()
	user, err := s.repo.RotateRefreshToken(ctx, hashRefreshToken(token), hashRefreshToken(refresh), time.Now().Add(RefreshTokenTTL))
	if errors.Is(err, errTokenRejected) {
		return Session{}, errUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	return s.newSession(user, refresh)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.RevokeRefreshToken(ctx, hashRefreshToken(token))
}

func (s *Service) Profile(ctx context.Context, userID string) (User, error) {
	user, err := s.repo.UserByID(ctx, userID)
	if errors.Is(err, errUserNotFound) {
		return User{}, errUnauthorized
	}
	return user, err
}

func (s *Service) newSession(user User, refresh string) (Session, error) {
	access, err := s.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return Session{}, fmt.Errorf("issue access token: %w", err)
	}
	return Session{User: user, AccessToken: access, RefreshToken: refresh}, nil
}

func loginEmail(raw string) string {
	email, err := normalizeEmail(raw)
	if err != nil {
		return ""
	}
	return email
}

func normalizeEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > maxEmailLen || !isPrintableASCII(email) {
		return "", apierr.Invalid("email is not valid")
	}
	return strings.ToLower(email), nil
}

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxNameLen || strings.ContainsFunc(name, unicode.IsControl) {
		return "", apierr.Invalid("name must be 1 to 100 characters")
	}
	return name, nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLen || len(password) > MaxPasswordBytes {
		return apierr.Invalid("password must be at least 8 characters and at most 72 bytes")
	}
	return nil
}

func isPrintableASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}
