package mailer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func fakeSMTP(t *testing.T, rcptReply string) (addr string, received chan []byte) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	received = make(chan []byte, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		c := textproto.NewConn(conn)
		_ = c.PrintfLine("220 ready")
		for {
			line, err := c.ReadLine()
			if err != nil {
				return
			}
			switch verb, _, _ := strings.Cut(line, " "); verb {
			case "DATA":
				_ = c.PrintfLine("354 go on")
				data, _ := c.ReadDotBytes()
				received <- data
				_ = c.PrintfLine("250 stored")
			case "RCPT":
				_ = c.PrintfLine("%s", rcptReply)
			default:
				_ = c.PrintfLine("250 ok")
			}
		}
	}()
	return l.Addr().String(), received
}

func newMailer(t *testing.T, addr string) *Mailer {
	t.Helper()
	m, err := New(Config{Addr: addr, From: "QueueTix <tiket@shop.test>"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSend(t *testing.T) {
	addr, received := fakeSMTP(t, "250 ok")
	image := bytes.Repeat([]byte{1, 2, 3}, 100)
	err := newMailer(t, addr).Send(t.Context(), Message{
		ID: "order-1", To: mail.Address{Name: "Ayu\r\nBcc: x@x.test", Address: "ayu@x.test"},
		Subject: "Tiket Señja\r\nBcc: y@y.test", Text: ".titik\nhalo", HTML: "<p>halo é</p>",
		Images: []Image{{ContentID: "qr1", Name: "tiket.png", PNG: image}},
	})
	if err != nil {
		t.Fatal(err)
	}

	msg, err := mail.ReadMessage(bufio.NewReader(bytes.NewReader(<-received)))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" || msg.Header.Get("Message-Id") != "<order-1@shop.test>" {
		t.Fatalf("headers = %v", msg.Header)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil || !strings.HasPrefix(subject, "Tiket Señja") {
		t.Fatalf("subject = %q, %v", subject, err)
	}

	related := parts(t, msg.Header.Get("Content-Type"), msg.Body)
	if len(related) != 2 {
		t.Fatalf("%d parts, want 2", len(related))
	}
	texts := parts(t, related[0].header.Get("Content-Type"), bytes.NewReader(related[0].body))
	if len(texts) != 2 || strings.TrimSpace(strings.ReplaceAll(string(texts[0].body), "\r", "")) != ".titik\nhalo" || string(texts[1].body) != "<p>halo é</p>" {
		t.Fatalf("texts = %q", texts)
	}
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(related[1].body)))
	if err != nil || !bytes.Equal(decoded, image) || related[1].header.Get("Content-Id") != "<qr1>" {
		t.Fatalf("image part is wrong: %v %v", related[1].header, err)
	}
}

type part struct {
	header textproto.MIMEHeader
	body   []byte
}

func parts(t *testing.T, contentType string, body io.Reader) []part {
	t.Helper()
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatal(err)
	}
	var out []part
	for r := multipart.NewReader(body, params["boundary"]); ; {
		p, err := r.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, part{p.Header, data})
	}
}

func TestSendFailures(t *testing.T) {
	msg := Message{ID: "1", To: mail.Address{Address: "ayu@x.test"}}

	rejecting, _ := fakeSMTP(t, "550 no such user")
	if err := newMailer(t, rejecting).Send(t.Context(), msg); err == nil || !strings.Contains(err.Error(), "no such user") {
		t.Errorf("rejected recipient: err = %v", err)
	}

	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := newMailer(t, silent.Addr().String()).Send(ctx, msg); err == nil {
		t.Error("silent server: expected an error")
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	for _, cfg := range []Config{{Addr: "mail", From: "a@x.test"}, {Addr: "mail:25", From: "nobody"}} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%+v accepted", cfg)
		}
	}
}
