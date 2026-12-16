package ticket

import "context"

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, userID string) ([]Ticket, error) {
	return s.repo.ticketsOf(ctx, userID)
}
