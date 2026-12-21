package payment

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Simulator struct {
	repo       *Repo
	key        string
	webhookURL string
	client     *http.Client
}

func NewSimulator(repo *Repo, key, webhookURL string) *Simulator {
	return &Simulator{repo: repo, key: key, webhookURL: webhookURL, client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Simulator) Send(ctx context.Context, orderID, status string) (int, string, error) {
	amount, err := s.repo.OrderAmount(ctx, orderID)
	if err != nil {
		return 0, "", err
	}
	body, err := SignMockNotification(s.key, orderID, amount, status)
	if err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return 0, "", fmt.Errorf("build webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("send webhook: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	reply, err := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if err != nil {
		return res.StatusCode, "", fmt.Errorf("read webhook reply: %w", err)
	}
	return res.StatusCode, string(bytes.TrimSpace(reply)), nil
}
