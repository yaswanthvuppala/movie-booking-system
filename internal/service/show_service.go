package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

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
	sf       singleflight.Group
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

// GetSeatMap returns the seat map for a show using a Cache-Aside pattern (key: seatmap:<showID>, TTL: 2s)
// with singleflight coalescing on cache misses so concurrent readers share one PostgreSQL query.
func (s *ShowService) GetSeatMap(ctx context.Context, showID uuid.UUID) ([]domain.ShowSeat, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cacheKey := seatMapCacheKey(showID)

	if s.rdb == nil {
		slog.Warn("redis client unavailable; falling back to PostgreSQL", "key", cacheKey)
	} else {
		cached, err := s.rdb.Get(ctx, cacheKey).Bytes()
		if err == nil {
			var seats []domain.ShowSeat
			if unmarshalErr := json.Unmarshal(cached, &seats); unmarshalErr == nil {
				slog.Debug("cache HIT", "key", cacheKey, "seats", len(seats))
				return seats, nil
			} else {
				slog.Warn("failed to unmarshal cached seatmap; falling back to PostgreSQL", "key", cacheKey, "error", unmarshalErr)
			}
		} else if errors.Is(err, redis.Nil) {
			slog.Debug("cache MISS; querying PostgreSQL", "key", cacheKey)
		} else {
			slog.Warn("redis GET failed; falling back to PostgreSQL", "key", cacheKey, "error", err)
		}
	}

	v, err, _ := s.sf.Do(showID.String(), func() (any, error) {
		fetchCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		// Re-check Redis in case a preceding flight populated it right before this call entered.
		if s.rdb != nil {
			if cached, getErr := s.rdb.Get(fetchCtx, cacheKey).Bytes(); getErr == nil {
				var seats []domain.ShowSeat
				if json.Unmarshal(cached, &seats) == nil {
					return seats, nil
				}
			}
		}

		seats, err := s.showRepo.ListSeatsByShow(fetchCtx, showID)
		if err != nil {
			return nil, err
		}
		if seats == nil {
			seats = []domain.ShowSeat{}
		}

		if s.rdb != nil {
			payload, marshalErr := json.Marshal(seats)
			if marshalErr != nil {
				slog.Warn("failed to marshal seatmap", "key", cacheKey, "error", marshalErr)
			} else if setErr := s.rdb.Set(fetchCtx, cacheKey, payload, seatMapCacheTTL).Err(); setErr != nil {
				slog.Warn("redis SET failed for seatmap", "key", cacheKey, "error", setErr)
			} else {
				slog.Debug("cache SET", "key", cacheKey, "ttl", seatMapCacheTTL, "seats", len(seats))
			}
		}

		return seats, nil
	})
	if err != nil {
		return nil, err
	}

	return v.([]domain.ShowSeat), nil
}

// GetSeatMapJSON returns the pre-encoded JSON array bytes for a show's seat map,
// avoiding redundant Unmarshal+Marshal work on Redis cache hits.
func (s *ShowService) GetSeatMapJSON(ctx context.Context, showID uuid.UUID) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cacheKey := seatMapCacheKey(showID)
	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, cacheKey).Bytes(); err == nil && len(cached) > 0 && cached[0] == '[' {
			slog.Debug("cache HIT (raw)", "key", cacheKey)
			return cached, nil
		}
	}

	seats, err := s.GetSeatMap(ctx, showID)
	if err != nil {
		return nil, err
	}
	if seats == nil {
		seats = []domain.ShowSeat{}
	}
	return json.Marshal(seats)
}
