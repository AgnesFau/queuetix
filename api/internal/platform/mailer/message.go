package mailer

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

const base64LineLength = 76

type Message struct {
	ID      string
	To      mail.Address
	Subject string
	Text    string
	HTML    string
	Images  []Image
}

type Image struct {
	ContentID string
	Name      string
	PNG       []byte
}

func (m Message) encode(from mail.Address, now time.Time) ([]byte, error) {
	var out bytes.Buffer
	related := multipart.NewWriter(&out)

	_, domain, _ := strings.Cut(from.Address, "@")
	for _, h := range [][2]string{
		{"From", from.String()},
		{"To", m.To.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + m.ID + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", `multipart/related; type="multipart/alternative"; boundary=` + related.Boundary()},
	} {
		fmt.Fprintf(&out, "%s: %s\r\n", h[0], h[1])
	}
	out.WriteString("\r\n")

	var body bytes.Buffer
	alternative := multipart.NewWriter(&body)
	for _, part := range [][2]string{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		if err := writeText(alternative, part[0], part[1]); err != nil {
			return nil, err
		}
	}
	if err := alternative.Close(); err != nil {
		return nil, fmt.Errorf("close message body: %w", err)
	}
	w, err := related.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + alternative.Boundary()}})
	if err != nil {
		return nil, fmt.Errorf("create message body: %w", err)
	}
	if _, err := body.WriteTo(w); err != nil {
		return nil, fmt.Errorf("write message body: %w", err)
	}
	for _, image := range m.Images {
		if err := writeImage(related, image); err != nil {
			return nil, err
		}
	}
	if err := related.Close(); err != nil {
		return nil, fmt.Errorf("close message: %w", err)
	}
	return out.Bytes(), nil
}

func writeText(w *multipart.Writer, contentType, text string) error {
	part, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return fmt.Errorf("create %s part: %w", contentType, err)
	}
	qp := quotedprintable.NewWriter(part)
	if _, err := io.WriteString(qp, text); err != nil {
		return fmt.Errorf("write %s part: %w", contentType, err)
	}
	if err := qp.Close(); err != nil {
		return fmt.Errorf("close %s part: %w", contentType, err)
	}
	return nil
}

func writeImage(w *multipart.Writer, image Image) error {
	part, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"image/png"},
		"Content-Transfer-Encoding": {"base64"},
		"Content-ID":                {"<" + image.ContentID + ">"},
		"Content-Disposition":       {mime.FormatMediaType("inline", map[string]string{"filename": image.Name})},
	})
	if err != nil {
		return fmt.Errorf("create image part: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(image.PNG)
	for len(encoded) > 0 {
		n := min(base64LineLength, len(encoded))
		if _, err := io.WriteString(part, encoded[:n]+"\r\n"); err != nil {
			return fmt.Errorf("write image part: %w", err)
		}
		encoded = encoded[n:]
	}
	return nil
}
