package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"time"
)

const sendTimeout = 30 * time.Second

type Config struct {
	Addr     string
	Username string
	Password string
	From     string
}

type Mailer struct {
	cfg  Config
	host string
	from mail.Address
}

func New(cfg Config) (*Mailer, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("parse SMTP_ADDR: %w", err)
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("parse MAIL_FROM: %w", err)
	}
	return &Mailer{cfg: cfg, host: host, from: *from}, nil
}

func (m *Mailer) Send(ctx context.Context, msg Message) (err error) {
	data, err := msg.encode(m.from, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", m.cfg.Addr)
	if err != nil {
		return fmt.Errorf("connect to smtp: %w", err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return fmt.Errorf("greet smtp: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start smtp tls: %w", err)
		}
	}
	if m.cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.host)); err != nil {
			return fmt.Errorf("smtp login: %w", err)
		}
	}
	if err := errors.Join(client.Mail(m.from.Address), client.Rcpt(msg.To.Address)); err != nil {
		return fmt.Errorf("smtp envelope: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write smtp data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finish smtp data: %w", err)
	}
	_ = client.Quit()
	return nil
}
