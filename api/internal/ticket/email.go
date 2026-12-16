package ticket

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"net/mail"
	"strings"
	texttemplate "text/template"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/mailer"
)

var (
	//go:embed email.html
	emailHTML string
	//go:embed email.txt
	emailText string

	htmlEmail = htmltemplate.Must(htmltemplate.New("email.html").Parse(emailHTML))
	textEmail = texttemplate.Must(texttemplate.New("email.txt").Parse(emailText))
)

var months = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

var jakarta = time.FixedZone("WIB", 7*60*60)

type Sender interface {
	Send(ctx context.Context, msg mailer.Message) error
}

type Emailer struct {
	repo      *Repo
	signer    *Signer
	sender    Sender
	publicURL string
}

func NewEmailer(repo *Repo, signer *Signer, sender Sender, publicURL string) *Emailer {
	return &Emailer{repo: repo, signer: signer, sender: sender, publicURL: strings.TrimRight(publicURL, "/")}
}

type emailData struct {
	Name       string
	EventName  string
	EventVenue string
	StartsAt   string
	TicketsURL string
	Tickets    []emailTicket
}

type emailTicket struct {
	Code     string
	Category string
	Image    htmltemplate.URL
}

func (e *Emailer) SendTickets(ctx context.Context, orderID string) error {
	p, err := e.repo.purchase(ctx, orderID)
	if err != nil {
		return err
	}
	if len(p.Tickets) == 0 {
		return errors.New("the order has no tickets")
	}

	data := emailData{
		Name: p.Name, EventName: p.EventName, EventVenue: p.EventVenue,
		StartsAt: formatTime(p.StartsAt), TicketsURL: e.publicURL + "/tickets",
	}
	msg := mailer.Message{
		ID:      "order-" + p.OrderID,
		To:      mail.Address{Name: p.Name, Address: p.Email},
		Subject: "E-ticket " + p.EventName,
	}
	for _, t := range p.Tickets {
		token, err := e.signer.Sign(t.ID, p.EventID)
		if err != nil {
			return err
		}
		png, err := QRCode(token)
		if err != nil {
			return err
		}
		cid := t.ID + "@queuetix"
		msg.Images = append(msg.Images, mailer.Image{ContentID: cid, Name: t.Code + ".png", PNG: png})
		data.Tickets = append(data.Tickets, emailTicket{Code: t.Code, Category: t.Category, Image: htmltemplate.URL("cid:" + cid)})
	}

	var html, text bytes.Buffer
	if err := errors.Join(htmlEmail.Execute(&html, data), textEmail.Execute(&text, data)); err != nil {
		return fmt.Errorf("render ticket email: %w", err)
	}
	msg.HTML, msg.Text = html.String(), text.String()
	return e.sender.Send(ctx, msg)
}

func formatTime(t time.Time) string {
	t = t.In(jakarta)
	return fmt.Sprintf("%d %s %d, %s WIB", t.Day(), months[t.Month()-1], t.Year(), t.Format("15.04"))
}
