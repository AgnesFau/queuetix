package ticket

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

const (
	tokenDomain = "queuetix-ticket-v1"
	idSize      = 16
	payloadSize = 2 * idSize
)

var (
	tokenEncoding = base64.RawURLEncoding.Strict()
	tokenLength   = tokenEncoding.EncodedLen(payloadSize + sha256.Size)
)

var ErrInvalidToken = errors.New("invalid ticket token")

type Signer struct {
	secret []byte
}

func NewSigner(secret string) *Signer {
	return &Signer{secret: []byte(secret)}
}

func (s *Signer) Sign(ticketID, eventID string) (string, error) {
	token := make([]byte, 0, payloadSize+sha256.Size)
	for _, id := range []string{ticketID, eventID} {
		if !uuid.Valid(id) {
			return "", fmt.Errorf("sign ticket: %q is not a UUID", id)
		}
		raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		if err != nil {
			return "", fmt.Errorf("sign ticket: %w", err)
		}
		token = append(token, raw...)
	}
	return tokenEncoding.EncodeToString(append(token, s.mac(token)...)), nil
}

func (s *Signer) Verify(token string) (ticketID, eventID string, err error) {
	if len(token) != tokenLength {
		return "", "", ErrInvalidToken
	}
	raw, err := tokenEncoding.DecodeString(token)
	if err != nil || len(raw) != payloadSize+sha256.Size {
		return "", "", ErrInvalidToken
	}
	payload, mac := raw[:payloadSize], raw[payloadSize:]
	if !hmac.Equal(mac, s.mac(payload)) {
		return "", "", ErrInvalidToken
	}
	return formatID(payload[:idSize]), formatID(payload[idSize:]), nil
}

func (s *Signer) mac(payload []byte) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(tokenDomain))
	h.Write(payload)
	return h.Sum(nil)
}

func formatID(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
