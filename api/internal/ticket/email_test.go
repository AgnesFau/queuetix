package ticket_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/mailer"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

const secret = "0123456789abcdef0123456789abcdef"

type outbox struct {
	sent []mailer.Message
	err  error
}

func (o *outbox) Send(_ context.Context, msg mailer.Message) error {
	if o.err != nil {
		return o.err
	}
	o.sent = append(o.sent, msg)
	return nil
}

type shop struct {
	*testshop.Shop
	orders *booking.Service
	emails *jobqueue.Queue
}

func newShop(t *testing.T) *shop {
	t.Helper()
	base := testshop.New(t, 900_000, 20)
	emails := jobqueue.New(base.Redis, jobqueue.TicketEmails)
	return &shop{Shop: base, emails: emails, orders: booking.NewService(booking.NewRepo(base.Pool), base.Stock, ticket.Issuer{}, emails)}
}

func (s *shop) paidOrder(user string, quantity int) string {
	s.T.Helper()
	id := s.Order(s.orders, user, quantity).ID
	if _, err := s.orders.Settle(s.T.Context(), id); err != nil {
		s.T.Fatal(err)
	}
	return id
}

func TestTicketEmail(t *testing.T) {
	s, box := newShop(t), &outbox{err: errors.New("smtp down")}
	emailer := ticket.NewEmailer(ticket.NewRepo(s.Pool), ticket.NewSigner(secret), box, "https://shop.test/")
	s.Exec(`UPDATE events SET name = 'Rock & <b>Roll</b>', starts_at = '2027-01-30T17:30:00Z'`)
	user := s.User()
	s.paidOrder(user, 2)

	if _, err := s.emails.Process(t.Context(), emailer.SendTickets); !errors.Is(err, box.err) {
		t.Fatalf("err = %v", err)
	}
	s.Redis.ZIncrBy(t.Context(), "jobs:ticket-emails:leased", -1e9, s.Redis.ZRange(t.Context(), "jobs:ticket-emails:leased", 0, 0).Val()[0])
	box.err = nil
	if _, err := s.emails.Process(t.Context(), emailer.SendTickets); err != nil {
		t.Fatal(err)
	}

	if len(box.sent) != 1 {
		t.Fatalf("%d emails sent, want 1", len(box.sent))
	}
	msg := box.sent[0]
	if want := testshop.Value[string](s.Shop, `SELECT email FROM users WHERE id = $1`, user); msg.To.Address != want {
		t.Errorf("sent to %q, want %q", msg.To.Address, want)
	}
	if !strings.Contains(msg.HTML, "Rock &amp; &lt;b&gt;Roll&lt;/b&gt;") || !strings.Contains(msg.Text, "Rock & <b>Roll</b>") {
		t.Errorf("event name is wrong: %s", msg.HTML)
	}
	if len(msg.Images) != 2 {
		t.Fatalf("%d QR images, want 2", len(msg.Images))
	}
	for _, image := range msg.Images {
		code := strings.TrimSuffix(image.Name, ".png")
		if testshop.Value[int](s.Shop, `SELECT count(*) FROM tickets WHERE code = $1`, code) != 1 {
			t.Errorf("unknown ticket code %q", code)
		}
		if !strings.Contains(msg.HTML, `src="cid:`+image.ContentID+`"`) {
			t.Errorf("HTML does not show image %q", image.ContentID)
		}
		if _, err := png.Decode(bytes.NewReader(image.PNG)); err != nil {
			t.Errorf("QR image: %v", err)
		}
		for _, text := range []string{code, "31 Januari 2027, 00.30 WIB", "https://shop.test/tickets"} {
			if !strings.Contains(msg.HTML, text) || !strings.Contains(msg.Text, text) {
				t.Errorf("email does not mention %q", text)
			}
		}
	}
}

func TestTicketEmailNeedsTickets(t *testing.T) {
	s, box := newShop(t), &outbox{}
	emailer := ticket.NewEmailer(ticket.NewRepo(s.Pool), ticket.NewSigner(secret), box, "")
	for _, id := range []string{s.Order(s.orders, s.User(), 1).ID, uuid.NewV7()} {
		if err := emailer.SendTickets(t.Context(), id); err == nil {
			t.Error("expected an error")
		}
	}
	if len(box.sent) != 0 {
		t.Fatalf("%d emails sent", len(box.sent))
	}
}
