package booking

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

const (
	MaxTicketsPerUser = 4

	expiryKey = "holds:expiry"

	operationTTLSeconds = 3600
)

var (
	ErrSoldOut      = errors.New("not enough stock")
	ErrTicketLimit  = errors.New("ticket limit reached")
	ErrBelowHeld    = errors.New("stock would become negative")
	ErrOrderPending = errors.New("another order is pending")
)

type Hold struct {
	OrderID   string
	EventID   string
	UserID    string
	Items     map[string]int
	ExpiresAt time.Time
}

type Stock struct {
	rdb *redis.Client
}

func NewStock(rdb *redis.Client) *Stock {
	return &Stock{rdb: rdb}
}

func StockKey(eventID, categoryID string) string {
	return "stock:" + eventID + ":" + categoryID
}

func boughtKey(eventID, userID string) string {
	return "bought:" + eventID + ":" + userID
}

func pendingKey(eventID, userID string) string {
	return "pending:" + eventID + ":" + userID
}

func ActiveHoldsKey(eventID string) string {
	return "holds_active:" + eventID
}

func holdKey(orderID string) string {
	return "hold:" + orderID
}

func (s *Stock) Load(ctx context.Context, eventID string, available map[string]int) error {
	keys := make([]string, 0, len(available))
	args := make([]any, 0, len(available))
	for categoryID, n := range available {
		keys = append(keys, StockKey(eventID, categoryID))
		args = append(args, n)
	}
	if err := lua.Load.Run(ctx, s.rdb, keys, args...).Err(); err != nil {
		return fmt.Errorf("load stock: %w", err)
	}
	return nil
}

var ErrStockChanged = errors.New("stock changed while resyncing")

type Resync struct {
	CategoryID string
	From       *int
	To         int
}

func (s *Stock) Resync(ctx context.Context, eventID string, changes []Resync) error {
	if len(changes) == 0 {
		return nil
	}
	keys := make([]string, len(changes))
	args := make([]any, 0, 2*len(changes))
	for i, c := range changes {
		keys[i] = StockKey(eventID, c.CategoryID)
		from := ""
		if c.From != nil {
			from = strconv.Itoa(*c.From)
		}
		args = append(args, from, c.To)
	}
	result, err := lua.Resync.Run(ctx, s.rdb, keys, args...).StringSlice()
	if err != nil {
		return fmt.Errorf("resync stock: %w", err)
	}
	if result[0] != "ok" {
		return fmt.Errorf("%w: %v", ErrStockChanged, result[1:])
	}
	return nil
}

func (s *Stock) Hold(ctx context.Context, h Hold) error {
	for _, quantity := range h.Items {
		if quantity < 1 {
			return fmt.Errorf("hold: quantity %d is not positive", quantity)
		}
	}
	if len(h.Items) == 0 {
		return errors.New("hold: no items")
	}

	keys := []string{
		pendingKey(h.EventID, h.UserID), boughtKey(h.EventID, h.UserID), ActiveHoldsKey(h.EventID),
		holdKey(h.OrderID), expiryKey,
	}
	args := []any{h.OrderID, h.EventID, h.UserID, MaxTicketsPerUser, h.ExpiresAt.Unix()}
	for categoryID, quantity := range h.Items {
		keys = append(keys, StockKey(h.EventID, categoryID))
		args = append(args, categoryID, quantity)
	}

	result, err := lua.Hold.Run(ctx, s.rdb, keys, args...).StringSlice()
	if err != nil {
		return fmt.Errorf("hold stock: %w", err)
	}
	switch result[0] {
	case "ok":
		return nil
	case "sold_out":
		return ErrSoldOut
	case "ticket_limit":
		return ErrTicketLimit
	case "order_pending":
		return ErrOrderPending
	default:
		return fmt.Errorf("hold stock: %v", result)
	}
}

func (s *Stock) Release(ctx context.Context, orderID string) (bool, error) {
	released, err := lua.Release.Run(ctx, s.rdb, []string{holdKey(orderID), expiryKey}, orderID).Bool()
	if err != nil {
		return false, fmt.Errorf("release stock: %w", err)
	}
	return released, nil
}

func (s *Stock) Adjust(ctx context.Context, eventID, categoryID string, delta int) error {
	keys := []string{StockKey(eventID, categoryID), "adjust:" + uuid.NewV7()}
	result, err := lua.Adjust.Run(ctx, s.rdb, keys, delta, operationTTLSeconds).Text()
	if err != nil {
		return fmt.Errorf("adjust stock: %w", err)
	}
	switch result {
	case "ok":
		return nil
	case "below_held":
		return ErrBelowHeld
	default:
		return fmt.Errorf("adjust stock: %s", result)
	}
}

func (s *Stock) Commit(ctx context.Context, orderID string) (bool, error) {
	committed, err := lua.Commit.Run(ctx, s.rdb, []string{holdKey(orderID), expiryKey}, orderID).Bool()
	if err != nil {
		return false, fmt.Errorf("commit stock: %w", err)
	}
	return committed, nil
}

func (s *Stock) ExpiredHolds(ctx context.Context, now time.Time, limit int) ([]string, error) {
	ids, err := s.rdb.ZRangeArgs(ctx, redis.ZRangeArgs{
		Key: expiryKey, Start: "-inf", Stop: now.Unix(), ByScore: true, Count: int64(limit),
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("list expired holds: %w", err)
	}
	return ids, nil
}
