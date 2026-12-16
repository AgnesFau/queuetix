package booking

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

const (
	maxListedOrders = 50
	HoldDuration    = 10 * time.Minute
	checkoutTimeout = 15 * time.Second
	releaseTimeout  = 5 * time.Second
)

var (
	errEventNotFound    = apierr.New(http.StatusNotFound, "event_not_found", "event not found")
	errCategoryNotFound = apierr.New(http.StatusNotFound, "category_not_found", "ticket category not found")
	errOrderNotFound    = apierr.New(http.StatusNotFound, "order_not_found", "order not found")
	errOrderNotPending  = apierr.New(http.StatusConflict, "order_not_pending", "only a pending order can be cancelled")
	errSoldOut          = apierr.New(http.StatusConflict, "sold_out", "not enough tickets left")
	errTicketLimit      = apierr.New(http.StatusConflict, "ticket_limit", "each account can buy at most 4 tickets per event")
	errOrderPending     = apierr.New(http.StatusConflict, "order_pending", "finish or cancel your pending order for this event first")
)

type Service struct {
	repo    *Repo
	stock   *Stock
	tickets TicketIssuer
	emails  EmailQueue
}

type TicketIssuer interface {
	Issue(ctx context.Context, tx pgx.Tx, orderID string) error
}

type EmailQueue interface {
	Enqueue(ctx context.Context, orderID string) error
}

func NewService(repo *Repo, stock *Stock, tickets TicketIssuer, emails EmailQueue) *Service {
	return &Service{repo: repo, stock: stock, tickets: tickets, emails: emails}
}

type CreateInput struct {
	EventID string      `json:"event_id"`
	Items   []ItemInput `json:"items"`
}

type ItemInput struct {
	CategoryID string `json:"category_id"`
	Quantity   int    `json:"quantity"`
}

func (s *Service) Create(ctx context.Context, userID, key string, in CreateInput) (Order, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkoutTimeout)
	defer cancel()

	existing, err := s.repo.OrderByKey(ctx, userID, key)
	if !errors.Is(err, errNotFound) {
		return existing, err
	}

	quantities, err := in.normalize()
	if err != nil {
		return Order{}, err
	}
	prices, err := s.repo.Prices(ctx, in.EventID)
	if err != nil {
		return Order{}, err
	}
	order := Order{
		ID:             uuid.NewV7(),
		UserID:         userID,
		EventID:        in.EventID,
		ExpiresAt:      time.Now().Add(HoldDuration).Truncate(time.Second),
		IdempotencyKey: key,
	}
	for _, item := range in.Items {
		price, ok := prices[item.CategoryID]
		if !ok {
			return Order{}, errCategoryNotFound
		}
		order.Items = append(order.Items, Item{CategoryID: item.CategoryID, Quantity: item.Quantity, UnitPrice: price})
		order.TotalAmount += price * int64(item.Quantity)
	}

	err = s.stock.Hold(ctx, Hold{
		OrderID: order.ID, EventID: order.EventID, UserID: userID, Items: quantities, ExpiresAt: order.ExpiresAt,
	})
	switch {
	case errors.Is(err, ErrSoldOut):
		return Order{}, errSoldOut
	case errors.Is(err, ErrTicketLimit):
		return Order{}, errTicketLimit
	case errors.Is(err, ErrOrderPending):
		return Order{}, errOrderPending
	case err != nil:
		s.releaseUnused(ctx, order.ID)
		return Order{}, err
	}

	created, err := s.repo.CreateOrder(ctx, order)
	if err == nil {
		return created, nil
	}
	if !errors.Is(err, errCommitUnknown) {
		s.releaseUnused(ctx, order.ID)
	}
	switch {
	case errors.Is(err, errDuplicateKey):
		return s.repo.OrderByKey(ctx, userID, key)
	case errors.Is(err, errAlreadyPending):
		return Order{}, errOrderPending
	}
	return Order{}, err
}

func (s *Service) Get(ctx context.Context, userID, id string) (Detail, error) {
	if !uuid.Valid(id) {
		return Detail{}, errOrderNotFound
	}
	d, err := s.repo.OrderDetail(ctx, userID, id)
	if errors.Is(err, errNotFound) {
		return Detail{}, errOrderNotFound
	}
	return d, err
}

func (s *Service) Find(ctx context.Context, id string) (Order, error) {
	if !uuid.Valid(id) {
		return Order{}, errOrderNotFound
	}
	o, err := s.repo.OrderByID(ctx, id)
	if errors.Is(err, errNotFound) {
		return Order{}, errOrderNotFound
	}
	return o, err
}

func (s *Service) List(ctx context.Context, userID string) ([]Detail, error) {
	return s.repo.OrdersOf(ctx, userID, maxListedOrders)
}

func (s *Service) Cancel(ctx context.Context, userID, id string) (Detail, error) {
	if !uuid.Valid(id) {
		return Detail{}, errOrderNotFound
	}
	id = strings.ToLower(id)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkoutTimeout)
	defer cancel()

	status, err := s.repo.CancelOrder(ctx, userID, id)
	if errors.Is(err, errNotFound) {
		return Detail{}, errOrderNotFound
	}
	if err != nil {
		return Detail{}, err
	}
	if status != StatusCancelled {
		return Detail{}, errOrderNotPending
	}
	if _, err := s.stock.Release(ctx, id); err != nil {
		return Detail{}, err
	}
	return s.Get(ctx, userID, id)
}

func (s *Service) Settle(ctx context.Context, id string) (string, error) {
	return s.finish(ctx, id, StatusPaid)
}

func (s *Service) Fail(ctx context.Context, id string) (string, error) {
	return s.finish(ctx, id, StatusFailed)
}

func (s *Service) finish(ctx context.Context, id, to string) (string, error) {
	status, changed, err := s.repo.FinishOrder(ctx, id, to, func(tx pgx.Tx) error { return s.tickets.Issue(ctx, tx, id) })
	if errors.Is(err, errNotFound) {
		return "", errOrderNotFound
	}
	if err != nil {
		return "", err
	}
	if changed && status == StatusPaidLate {
		slog.WarnContext(ctx, "order paid too late, refund it manually", "order_id", id)
	}
	if status == StatusPaid {
		if err := s.emails.Enqueue(ctx, id); err != nil {
			return "", err
		}
		_, err = s.stock.Commit(ctx, id)
	} else {
		_, err = s.stock.Release(ctx, id)
	}
	return status, err
}

func (s *Service) releaseUnused(ctx context.Context, orderID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if _, err := s.stock.Release(ctx, orderID); err != nil {
		slog.ErrorContext(ctx, "release unused hold failed", "order_id", orderID, "err", err)
	}
}

func (in *CreateInput) normalize() (map[string]int, error) {
	in.EventID = strings.ToLower(in.EventID)
	if !uuid.Valid(in.EventID) {
		return nil, errEventNotFound
	}
	if len(in.Items) == 0 {
		return nil, apierr.Invalid("items must not be empty")
	}
	quantities := make(map[string]int, len(in.Items))
	total := 0
	for i := range in.Items {
		item := &in.Items[i]
		item.CategoryID = strings.ToLower(item.CategoryID)
		if !uuid.Valid(item.CategoryID) {
			return nil, errCategoryNotFound
		}
		if item.Quantity < 1 {
			return nil, apierr.Invalid("quantity must be at least 1")
		}
		if item.Quantity > MaxTicketsPerUser {
			return nil, errTicketLimit
		}
		if _, ok := quantities[item.CategoryID]; ok {
			return nil, apierr.Invalid("each ticket category can only appear once")
		}
		quantities[item.CategoryID] = item.Quantity
		total += item.Quantity
	}
	if total > MaxTicketsPerUser {
		return nil, errTicketLimit
	}
	return quantities, nil
}
