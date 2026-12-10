package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

const seatMapCacheTTL = 2 * time.Second

func seatMapCacheKey(showID uuid.UUID) string {
	return fmt.Sprintf("seatmap:%s", showID.String())
}

// ShowService coordinates show browsing operations and caches seat maps in Redis.
type ShowService struct {
	showRepo domain.ShowRepository
	rdb      *redis.Client
}

func NewShowService(showRepo domain.ShowRepository, rdb *redis.Client) *ShowService {
	return &ShowService{
		showRepo: showRepo,
		rdb:      rdb,
	}
}

func (s *ShowService) ListShowsByMovie(ctx context.Context, movieID uuid.UUID, city string) ([]domain.ShowDetails, error) {
	return s.showRepo.ListShowsByMovie(ctx, movieID, city)
}

// GetSeatMap returns the seat map for a show using a Cache-Aside pattern (key: seatmap:<showID>, TTL: 2s).
// If Redis is unavailable or returns an error on Get/Set, it logs a warning and falls back to PostgreSQL.
func (s *ShowService) GetSeatMap(ctx context.Context, showID uuid.UUID) ([]domain.ShowSeat, error) {
	cacheKey := seatMapCacheKey(showID)

	if s.rdb == nil {
		log.Printf("warning: redis client is unavailable for key %s; falling back to PostgreSQL", cacheKey)
	} else {
		cached, err := s.rdb.Get(ctx, cacheKey).Bytes()
		if err == nil {
			var seats []domain.ShowSeat
			if unmarshalErr := json.Unmarshal(cached, &seats); unmarshalErr == nil {
				log.Printf("cache HIT %s (%d seats)", cacheKey, len(seats))
				return seats, nil
			} else {
				log.Printf("warning: failed to unmarshal cached seatmap for key %s: %v; falling back to PostgreSQL", cacheKey, unmarshalErr)
			}
		} else if errors.Is(err, redis.Nil) {
			log.Printf("cache MISS %s; querying PostgreSQL", cacheKey)
		} else {
			log.Printf("warning: redis GET failed for key %s: %v; falling back to PostgreSQL", cacheKey, err)
		}
	}

	seats, err := s.showRepo.ListSeatsByShow(ctx, showID)
	if err != nil {
		return nil, err
	}

	if s.rdb != nil {
		payload, err := json.Marshal(seats)
		if err != nil {
			log.Printf("warning: failed to marshal seatmap for key %s: %v", cacheKey, err)
		} else if err := s.rdb.Set(ctx, cacheKey, payload, seatMapCacheTTL).Err(); err != nil {
			log.Printf("warning: redis SET failed for key %s: %v", cacheKey, err)
		} else {
			log.Printf("cache SET %s (ttl=%s, %d seats)", cacheKey, seatMapCacheTTL, len(seats))
		}
	}

	return seats, nil
}
