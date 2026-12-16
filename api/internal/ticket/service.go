package ticket

import (
	"context"
	"errors"
	"net/http"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

var errTicketNotFound = apierr.New(http.StatusNotFound, "ticket_not_found", "ticket not found")

type Service struct {
	repo   *Repo
	signer *Signer
}

func NewService(repo *Repo, signer *Signer) *Service {
	return &Service{repo: repo, signer: signer}
}

func (s *Service) List(ctx context.Context, userID string) ([]Ticket, error) {
	return s.repo.ticketsOf(ctx, userID)
}

func (s *Service) QRCode(ctx context.Context, userID, ticketID string) ([]byte, error) {
	if !uuid.Valid(ticketID) {
		return nil, errTicketNotFound
	}
	eventID, err := s.repo.eventOfTicket(ctx, userID, ticketID)
	if errors.Is(err, errNotFound) {
		return nil, errTicketNotFound
	}
	if err != nil {
		return nil, err
	}
	token, err := s.signer.Sign(ticketID, eventID)
	if err != nil {
		return nil, err
	}
	return QRCode(token)
}
