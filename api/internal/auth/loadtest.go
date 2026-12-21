package auth

import (
	"context"
	"fmt"
	"time"
)

const (
	LoadTestDomain      = "loadtest.queuetix.invalid"
	MaxLoadTestUsers    = 100_000
	MaxLoadTestTokenTTL = 24 * time.Hour
	loadTestBatch       = 1000
)

type LoadTestUser struct {
	ID    string
	Email string
	Token string
}

func LoadTestEmail(n int) string {
	return fmt.Sprintf("loadtest-%06d@%s", n, LoadTestDomain)
}

func SeedLoadTestUsers(ctx context.Context, repo *Repo, tokens *TokenIssuer, count int, ttl time.Duration) ([]LoadTestUser, error) {
	if count < 1 || count > MaxLoadTestUsers {
		return nil, fmt.Errorf("count must be between 1 and %d", MaxLoadTestUsers)
	}
	if ttl <= 0 || ttl > MaxLoadTestTokenTTL {
		return nil, fmt.Errorf("token lifetime must be between 1s and %s", MaxLoadTestTokenTTL)
	}
	users := make([]LoadTestUser, 0, count)
	for start := 1; start <= count; start += loadTestBatch {
		end := min(start+loadTestBatch-1, count)
		emails := make([]string, 0, end-start+1)
		for n := start; n <= end; n++ {
			emails = append(emails, LoadTestEmail(n))
		}
		ids, err := repo.EnsureUsers(ctx, emails, "Load Test")
		if err != nil {
			return nil, err
		}
		for _, email := range emails {
			id, ok := ids[email]
			if !ok {
				return nil, fmt.Errorf("user %s was not created", email)
			}
			token, err := tokens.IssueFor(id, RoleUser, ttl)
			if err != nil {
				return nil, err
			}
			users = append(users, LoadTestUser{ID: id, Email: email, Token: token})
		}
	}
	return users, nil
}
