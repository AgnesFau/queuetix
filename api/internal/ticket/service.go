package ticket

import (
	"context"
	"errors"
	"net/http"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

var (
	errTicketNotFound    = apierr.New(http.StatusNotFound, "ticket_not_found", "ticket not found")
	errInvalidTicket     = apierr.New(http.StatusBadRequest, "invalid_ticket", "this QR code is not a QueueTix ticket")
	errTicketAlreadyUsed = apierr.New(http.StatusConflict, "ticket_already_used", "this ticket has already been scanned")
)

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

func (s *Service) Validate(ctx context.Context, token string) (Admission, error) {
	ticketID, eventID, err := s.signer.Verify(token)
	if err != nil {
		return Admission{}, errInvalidTicket
	}
	a, err := s.repo.markUsed(ctx, ticketID, eventID)
	switch {
	case errors.Is(err, errNotFound):
		return Admission{}, errTicketNotFound
	case errors.Is(err, errAlreadyUsed):
		return Admission{}, errTicketAlreadyUsed
	}
	return a, err
}
