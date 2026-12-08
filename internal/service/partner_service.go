package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

type PartnerService struct {
	theatreRepo domain.TheatreRepository
	screenRepo  domain.ScreenRepository
	showRepo    domain.ShowRepository
}

func NewPartnerService(
	theatreRepo domain.TheatreRepository,
	screenRepo domain.ScreenRepository,
	showRepo domain.ShowRepository,
) *PartnerService {
	return &PartnerService{
		theatreRepo: theatreRepo,
		screenRepo:  screenRepo,
		showRepo:    showRepo,
	}
}

func (s *PartnerService) ListMyTheatres(ctx context.Context, partnerID uuid.UUID) ([]domain.Theatre, error) {
	if partnerID == uuid.Nil {
		return nil, errors.New("partner_id is required")
	}
	return s.theatreRepo.ListTheatresByPartner(ctx, partnerID)
}

func (s *PartnerService) CreateTheatre(ctx context.Context, partnerID uuid.UUID, req domain.CreateTheatreRequest) (*domain.Theatre, error) {
	if partnerID == uuid.Nil {
		return nil, errors.New("partner_id is required")
	}
	return s.theatreRepo.CreateTheatre(ctx, partnerID, req)
}

func (s *PartnerService) CreateScreen(ctx context.Context, partnerID uuid.UUID, req domain.CreateScreenRequest) (*domain.Screen, error) {
	theatre, err := s.theatreRepo.GetTheatreByID(ctx, req.TheatreID)
	if err != nil {
		return nil, err
	}
	if err := verifyTheatreOwnershipAndStatus(theatre, partnerID); err != nil {
		return nil, err
	}

	return s.screenRepo.CreateScreen(ctx, req)
}

func (s *PartnerService) CreateShow(ctx context.Context, partnerID uuid.UUID, req domain.CreateShowRequest) (*domain.Show, error) {
	theatre, err := s.screenRepo.GetTheatreByScreenID(ctx, req.ScreenID)
	if err != nil {
		return nil, err
	}
	if err := verifyTheatreOwnershipAndStatus(theatre, partnerID); err != nil {
		return nil, err
	}

	return s.showRepo.CreateShow(ctx, req)
}

func verifyTheatreOwnershipAndStatus(theatre *domain.Theatre, partnerID uuid.UUID) error {
	if theatre.PartnerID != partnerID {
		return domain.ErrForbidden
	}
	if theatre.Status != domain.TheatreStatusActive {
		return domain.ErrTheatreNotActive
	}
	return nil
}
