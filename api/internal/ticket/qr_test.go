package ticket

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestQRCode(t *testing.T) {
	token, err := NewSigner(testSecret).Sign(uuid.NewV7(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := QRCode(token)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size.X != size.Y || size.X < 300 {
		t.Fatalf("image is %v", size)
	}
	if file := os.Getenv("QR_OUT"); file != "" {
		_ = os.WriteFile(file, raw, 0o600)
		_ = os.WriteFile(file+".txt", []byte(token), 0o600)
	}
}

func TestQRCodeRejectsTooMuchData(t *testing.T) {
	if _, err := QRCode(strings.Repeat("x", 5000)); err == nil {
		t.Fatal("expected an error")
	}
}
