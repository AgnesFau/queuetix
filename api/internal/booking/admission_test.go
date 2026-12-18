package booking_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestOrderNeedsAdmission(t *testing.T) {
	s := newShop(t, 10, 10)
	users := s.newUsers(2)
	ayu, budi := users[0], users[1]
	otherEvent, _, _ := s.newEvent(5, 5)
	token := s.admit(s.event.ID, ayu)

	for name, tt := range map[string]struct{ user, token string }{
		"no token":               {ayu, ""},
		"wrong token":            {ayu, "nope"},
		"token of another buyer": {budi, token},
		"token of another event": {ayu, s.admit(otherEvent.ID, ayu)},
		"buyer who never queued": {uuid.NewV7(), ""},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.order(tt.user, tt.token, uuid.NewV7(), s.body(1, 0)), http.StatusForbidden, "admission_required")
		})
	}
	s.wantStock(10, 10)
	upper := strings.ReplaceAll(s.body(1, 0), s.event.ID, strings.ToUpper(s.event.ID))
	decode[order](t, s.order(ayu, token, uuid.NewV7(), upper), http.StatusCreated)
}

func TestAdmissionTokenWorksAgainAfterACancelledOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	token := s.admit(s.event.ID, user)

	first := decode[order](t, s.order(user, token, uuid.NewV7(), s.body(1, 0)), http.StatusCreated)
	s.rdb.Del(t.Context(), "admitted:"+s.event.ID+":"+user)
	if rec := s.do(user, http.MethodPost, "/orders/"+first.ID+"/cancel", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("cancelling without a token: %d %s", rec.Code, rec.Body)
	}

	s.rdb.Set(t.Context(), "admitted:"+s.event.ID+":"+user, token, 0)
	decode[order](t, s.order(user, token, uuid.NewV7(), s.body(1, 0)), http.StatusCreated)
	s.wantStock(9, 10)
}

func TestStoredResponseIsReplayedAfterTheTokenExpired(t *testing.T) {
	s := newShop(t, 10, 10)
	user, key := s.newUsers(1)[0], uuid.NewV7()
	token := s.admit(s.event.ID, user)
	first := decode[order](t, s.order(user, token, key, s.body(1, 0)), http.StatusCreated)
	s.rdb.Del(t.Context(), "admitted:"+s.event.ID+":"+user)

	if again := decode[order](t, s.order(user, token, key, s.body(1, 0)), http.StatusCreated); again.ID != first.ID {
		t.Fatalf("replayed order %s, want %s", again.ID, first.ID)
	}
	wantError(t, s.order(user, token, uuid.NewV7(), s.body(1, 0)), http.StatusForbidden, "admission_required")
}
