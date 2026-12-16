package ticket

import (
	"fmt"

	"rsc.io/qr"
)

func QRCode(token string) ([]byte, error) {
	code, err := qr.Encode(token, qr.M)
	if err != nil {
		return nil, fmt.Errorf("encode qr: %w", err)
	}
	return code.PNG(), nil
}
