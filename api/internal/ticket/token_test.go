package ticket

import (
	"errors"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestTokenRoundTrip(t *testing.T) {
	s := NewSigner(testSecret)
	ticketID, eventID := uuid.NewV7(), uuid.NewV7()
	token, err := s.Sign(strings.ToUpper(ticketID), eventID)
	if err != nil {
		t.Fatal(err)
	}
	gotTicket, gotEvent, err := s.Verify(token)
	if err != nil || gotTicket != ticketID || gotEvent != eventID {
		t.Fatalf("got %q %q %v, want %q %q", gotTicket, gotEvent, err, ticketID, eventID)
	}
}

func TestChangingAnyCharacterInvalidatesTheToken(t *testing.T) {
	s := NewSigner(testSecret)
	token, err := s.Sign(uuid.NewV7(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_=\n "
	for i := range token {
		for _, c := range alphabet {
			changed := token[:i] + string(c) + token[i+1:]
			if changed == token {
				continue
			}
			if _, _, err := s.Verify(changed); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("character %d changed to %q is still valid", i, c)
			}
		}
	}
}

func TestVerifyRejects(t *testing.T) {
	token, err := NewSigner(testSecret).Sign(uuid.NewV7(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct{ secret, token string }{
		"other secret": {"another-secret", token},
		"empty":        {testSecret, ""},
		"cut off":      {testSecret, token[:len(token)-1]},
		"extended":     {testSecret, token + "A"},
		"newline":      {testSecret, token + "\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, _, err := NewSigner(tt.secret).Verify(tt.token); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestSignRejectsInvalidIDs(t *testing.T) {
	if _, err := NewSigner(testSecret).Sign("x", uuid.NewV7()); err == nil {
		t.Fatal("expected an error")
	}
}
