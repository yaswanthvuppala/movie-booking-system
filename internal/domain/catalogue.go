package domain

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	TheatreStatusPendingApproval = "PENDING_APPROVAL"
	TheatreStatusActive          = "ACTIVE"
	TheatreStatusSuspended       = "SUSPENDED"
)

var (
	ErrConflict          = errors.New("resource already exists")
	ErrReferenceNotFound = errors.New("referenced resource not found")
	ErrNotFound          = errors.New("resource not found")
	ErrForbidden         = errors.New("you do not have permission to manage this theatre")
	ErrTheatreNotActive  = errors.New("theatre must be ACTIVE to perform this operation")
	ErrShowTimeOverlap   = errors.New("show time overlaps with an existing show on this screen")
)

type Movie struct {
	ID              uuid.UUID  `json:"id"`
	Title           string     `json:"title"`
	Description     string     `json:"description,omitempty"`
	DurationMinutes int        `json:"duration_minutes"`
	Language        string     `json:"language"`
	ReleaseDate     *time.Time `json:"release_date,omitempty"`
	PosterURL       string     `json:"poster_url,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type Theatre struct {
	ID        uuid.UUID `json:"id"`
	PartnerID uuid.UUID `json:"partner_id"`
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	City      string    `json:"city"`
	Status    string    `json:"status"`
	Screens   []Screen  `json:"screens,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Screen struct {
	ID         uuid.UUID      `json:"id"`
	TheatreID  uuid.UUID      `json:"theatre_id"`
	ScreenName string         `json:"screen_name"`
	TotalSeats int            `json:"total_seats,omitempty"`
	SeatCounts map[string]int `json:"seat_counts,omitempty"`
	Seats      []Seat         `json:"seats,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

type City struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateCityRequest struct {
	Name string `json:"name"`
}

func (r *CreateCityRequest) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len(r.Name) > 100 {
		return errors.New("city name is required and must be at most 100 characters")
	}
	return nil
}

type Seat struct {
	ID         uuid.UUID `json:"id"`
	ScreenID   uuid.UUID `json:"screen_id"`
	RowLabel   string    `json:"row_label"`
	SeatNumber int       `json:"seat_number"`
	SeatType   string    `json:"seat_type"`
}

type Show struct {
	ID               uuid.UUID `json:"id"`
	MovieID          uuid.UUID `json:"movie_id"`
	ScreenID         uuid.UUID `json:"screen_id"`
	StartTime        time.Time `json:"start_time"`
	EndTime          time.Time `json:"end_time"`
	SeatsInitialized int64     `json:"seats_initialized"`
	CreatedAt        time.Time `json:"created_at"`
}

type ShowDetails struct {
	ID             uuid.UUID `json:"id"`
	MovieID        uuid.UUID `json:"movie_id"`
	ScreenID       uuid.UUID `json:"screen_id"`
	ScreenName     string    `json:"screen_name"`
	TheatreID      uuid.UUID `json:"theatre_id"`
	TheatreName    string    `json:"theatre_name"`
	TheatreAddress string    `json:"theatre_address"`
	City           string    `json:"city"`
	StartTime      time.Time `json:"start_time"`
	EndTime        time.Time `json:"end_time"`
}

type ShowSeat struct {
	ID         uuid.UUID  `json:"id"`
	ShowID     uuid.UUID  `json:"show_id"`
	SeatID     uuid.UUID  `json:"seat_id"`
	RowLabel   string     `json:"row_label"`
	SeatNumber int        `json:"seat_number"`
	SeatType   string     `json:"seat_type"`
	Status     string     `json:"status"`
	Price      float64    `json:"price"`
	HeldUntil  *time.Time `json:"held_until,omitempty"`
}

type CreateMovieRequest struct {
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DurationMinutes int     `json:"duration_minutes"`
	Language        string  `json:"language"`
	ReleaseDate     *string `json:"release_date"`
	PosterURL       string  `json:"poster_url"`
}

func (r *CreateMovieRequest) Validate() error {
	r.Title = strings.TrimSpace(r.Title)
	r.Description = strings.TrimSpace(r.Description)
	r.Language = strings.TrimSpace(r.Language)
	r.PosterURL = strings.TrimSpace(r.PosterURL)

	if r.Title == "" || len(r.Title) > 200 {
		return errors.New("title is required and must be at most 200 characters")
	}
	if r.DurationMinutes <= 0 {
		return errors.New("duration_minutes must be greater than 0")
	}
	if r.Language == "" || len(r.Language) > 50 {
		return errors.New("language is required and must be at most 50 characters")
	}
	if r.ReleaseDate != nil {
		trimmed := strings.TrimSpace(*r.ReleaseDate)
		if trimmed == "" {
			return errors.New("release_date cannot be empty when provided")
		}
		if _, err := time.Parse("2006-01-02", trimmed); err != nil {
			return errors.New("release_date must be in YYYY-MM-DD format")
		}
		r.ReleaseDate = &trimmed
	}
	if r.PosterURL != "" {
		if len(r.PosterURL) > 2048 {
			return errors.New("poster_url must be at most 2048 characters")
		}
		if !strings.HasPrefix(r.PosterURL, "/uploads/") {
			u, err := url.ParseRequestURI(r.PosterURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return errors.New("poster_url must be a valid http, https, or /uploads/ URL")
			}
		}
	}
	return nil
}

type CreateTheatreRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
}

func (r *CreateTheatreRequest) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	r.Address = strings.TrimSpace(r.Address)
	r.City = strings.TrimSpace(r.City)

	if r.Name == "" || len(r.Name) > 200 {
		return errors.New("name is required and must be at most 200 characters")
	}
	if r.Address == "" {
		return errors.New("address is required")
	}
	if r.City == "" || len(r.City) > 100 {
		return errors.New("city is required and must be at most 100 characters")
	}
	return nil
}

type CreateSeatInput struct {
	RowLabel   string `json:"row_label"`
	SeatNumber int    `json:"seat_number"`
	SeatType   string `json:"seat_type"`
}

type CreateScreenRequest struct {
	TheatreID  uuid.UUID         `json:"theatre_id"`
	ScreenName string            `json:"screen_name"`
	Seats      []CreateSeatInput `json:"seats"`
}

func (r *CreateScreenRequest) Validate() error {
	r.ScreenName = strings.TrimSpace(r.ScreenName)

	if r.TheatreID == uuid.Nil {
		return errors.New("theatre_id is required")
	}
	if r.ScreenName == "" || len(r.ScreenName) > 100 {
		return errors.New("screen_name is required and must be at most 100 characters")
	}

	seen := make(map[string]struct{}, len(r.Seats))
	for i := range r.Seats {
		r.Seats[i].RowLabel = strings.TrimSpace(r.Seats[i].RowLabel)
		r.Seats[i].SeatType = strings.TrimSpace(strings.ToLower(r.Seats[i].SeatType))

		if r.Seats[i].RowLabel == "" || len(r.Seats[i].RowLabel) > 10 {
			return fmt.Errorf("seats[%d].row_label is required and must be at most 10 characters", i)
		}
		if r.Seats[i].SeatNumber <= 0 {
			return fmt.Errorf("seats[%d].seat_number must be greater than 0", i)
		}
		switch r.Seats[i].SeatType {
		case "regular", "premium", "recliner":
		default:
			return fmt.Errorf("seats[%d].seat_type must be one of: regular, premium, recliner", i)
		}

		key := fmt.Sprintf("%s-%d", r.Seats[i].RowLabel, r.Seats[i].SeatNumber)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate seat %s-%d in request", r.Seats[i].RowLabel, r.Seats[i].SeatNumber)
		}
		seen[key] = struct{}{}
	}
	return nil
}

type SeatClassPrices struct {
	Regular  *float64 `json:"regular,omitempty"`
	Premium  *float64 `json:"premium,omitempty"`
	Recliner *float64 `json:"recliner,omitempty"`
}

type CreateShowRequest struct {
	MovieID    uuid.UUID        `json:"movie_id"`
	ScreenID   uuid.UUID        `json:"screen_id"`
	StartTime  time.Time        `json:"start_time"`
	EndTime    time.Time        `json:"end_time"`
	Price      *float64         `json:"price,omitempty"`
	SeatPrices *SeatClassPrices `json:"seat_prices,omitempty"`
}

func (r *CreateShowRequest) Validate() error {
	if r.MovieID == uuid.Nil {
		return errors.New("movie_id is required")
	}
	if r.ScreenID == uuid.Nil {
		return errors.New("screen_id is required")
	}
	if r.StartTime.IsZero() {
		return errors.New("start_time is required")
	}
	if r.EndTime.IsZero() {
		return errors.New("end_time is required")
	}
	if !r.EndTime.After(r.StartTime) {
		return errors.New("end_time must be after start_time")
	}
	if r.Price != nil && *r.Price < 0 {
		return errors.New("price must be >= 0")
	}
	if r.SeatPrices != nil {
		if r.SeatPrices.Regular != nil && *r.SeatPrices.Regular < 0 {
			return errors.New("seat_prices.regular must be >= 0")
		}
		if r.SeatPrices.Premium != nil && *r.SeatPrices.Premium < 0 {
			return errors.New("seat_prices.premium must be >= 0")
		}
		if r.SeatPrices.Recliner != nil && *r.SeatPrices.Recliner < 0 {
			return errors.New("seat_prices.recliner must be >= 0")
		}
	}
	hasClassPrice := r.SeatPrices != nil &&
		(r.SeatPrices.Regular != nil || r.SeatPrices.Premium != nil || r.SeatPrices.Recliner != nil)
	if r.Price == nil && !hasClassPrice {
		return errors.New("price or seat_prices is required and must be >= 0")
	}
	return nil
}

func (r CreateShowRequest) ResolvePrices() (regular, premium, recliner float64) {
	var base float64
	switch {
	case r.Price != nil:
		base = *r.Price
	case r.SeatPrices != nil && r.SeatPrices.Regular != nil:
		base = *r.SeatPrices.Regular
	case r.SeatPrices != nil && r.SeatPrices.Premium != nil:
		base = *r.SeatPrices.Premium
	case r.SeatPrices != nil && r.SeatPrices.Recliner != nil:
		base = *r.SeatPrices.Recliner
	}

	regular, premium, recliner = base, base, base
	if r.SeatPrices != nil {
		if r.SeatPrices.Regular != nil {
			regular = *r.SeatPrices.Regular
		}
		if r.SeatPrices.Premium != nil {
			premium = *r.SeatPrices.Premium
		}
		if r.SeatPrices.Recliner != nil {
			recliner = *r.SeatPrices.Recliner
		}
	}
	return regular, premium, recliner
}

type UpdateTheatreStatusRequest struct {
	Status string `json:"status"`
}

func (r *UpdateTheatreStatusRequest) Validate() error {
	r.Status = strings.TrimSpace(strings.ToUpper(r.Status))
	switch r.Status {
	case TheatreStatusPendingApproval, TheatreStatusActive, TheatreStatusSuspended:
		return nil
	default:
		return errors.New("status must be one of: PENDING_APPROVAL, ACTIVE, SUSPENDED")
	}
}

type MovieRepository interface {
	CreateMovie(ctx context.Context, req CreateMovieRequest) (*Movie, error)
	ListMovies(ctx context.Context, city string) ([]Movie, error)
	UpdatePosterURL(ctx context.Context, movieID uuid.UUID, posterURL string) (*Movie, error)
}

type TheatreRepository interface {
	CreateTheatre(ctx context.Context, partnerID uuid.UUID, req CreateTheatreRequest) (*Theatre, error)
	GetTheatreByID(ctx context.Context, theatreID uuid.UUID) (*Theatre, error)
	UpdateTheatreStatus(ctx context.Context, theatreID uuid.UUID, status string) (*Theatre, error)
	ListTheatresByPartner(ctx context.Context, partnerID uuid.UUID) ([]Theatre, error)
	ListAllTheatres(ctx context.Context) ([]Theatre, error)
}

type ScreenRepository interface {
	CreateScreen(ctx context.Context, req CreateScreenRequest) (*Screen, error)
	GetTheatreByScreenID(ctx context.Context, screenID uuid.UUID) (*Theatre, error)
}

type ShowRepository interface {
	CreateShow(ctx context.Context, req CreateShowRequest) (*Show, error)
	ListShowsByMovie(ctx context.Context, movieID uuid.UUID, city string) ([]ShowDetails, error)
	ListSeatsByShow(ctx context.Context, showID uuid.UUID) ([]ShowSeat, error)
}

type CityRepository interface {
	CreateCity(ctx context.Context, name string) (*City, error)
	ListCities(ctx context.Context) ([]City, error)
}
