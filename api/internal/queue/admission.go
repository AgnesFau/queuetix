package queue

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const AdmissionTTL = 10 * time.Minute

type Admissions struct {
	rdb *redis.Client
}

func NewAdmissions(rdb *redis.Client) *Admissions {
	return &Admissions{rdb: rdb}
}

func admittedKey(eventID, userID string) string {
	return "admitted:" + eventID + ":" + userID
}

func (a *Admissions) Issue(ctx context.Context, eventID, userID string) (string, error) {
	token := rand.Text()
	if err := a.rdb.Set(ctx, admittedKey(eventID, userID), token, AdmissionTTL).Err(); err != nil {
		return "", fmt.Errorf("issue admission token: %w", err)
	}
	return token, nil
}

func (a *Admissions) Valid(ctx context.Context, eventID, userID, token string) (bool, error) {
	issued, err := a.rdb.Get(ctx, admittedKey(eventID, userID)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read admission token: %w", err)
	}
	return subtle.ConstantTimeCompare([]byte(issued), []byte(token)) == 1, nil
}
