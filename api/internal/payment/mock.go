package payment

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

type Mock struct {
	key string
}

func NewMock(key string) *Mock {
	return &Mock{key: key}
}

func (m *Mock) Name() string { return "mock" }

func (m *Mock) CreateTransaction(_ context.Context, t Transaction) (Checkout, error) {
	return Checkout{Token: "mock-" + t.OrderID, RedirectURL: t.FinishURL}, nil
}

func (m *Mock) ParseNotification(body []byte) (Notification, error) {
	return parseSignedNotification(body, m.key)
}

var mockStatusCodes = map[string]string{
	"settlement": "200",
	"pending":    "201",
	"cancel":     "200",
	"expire":     "407",
	"deny":       "202",
}

func MockStatuses() []string {
	return []string{"settlement", "pending", "cancel", "expire", "deny"}
}

func SignMockNotification(key, orderID string, amount int64, status string) ([]byte, error) {
	code, ok := mockStatusCodes[status]
	if !ok {
		return nil, fmt.Errorf("unknown mock status %q", status)
	}
	gross := strconv.FormatInt(amount, 10) + ".00"
	n := midtransNotification{
		OrderID:           orderID,
		TransactionID:     "mock-" + orderID,
		TransactionStatus: status,
		StatusCode:        code,
		GrossAmount:       gross,
		SignatureKey:      notificationSignature(orderID, code, gross, key),
	}
	if status == "settlement" {
		n.FraudStatus = "accept"
	}
	body, err := json.Marshal(n)
	if err != nil {
		return nil, fmt.Errorf("encode mock notification: %w", err)
	}
	return body, nil
}
