package lock

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

var _ domain.SeatLockProvider = (*RedisSeatLockProvider)(nil)

var (
	lockAllScript = redis.NewScript(`
for _, key in ipairs(KEYS) do
	if redis.call('EXISTS', key) == 1 then
		return 0
	end
end

local userID = ARGV[1]
local ttlSeconds = tonumber(ARGV[2])
for _, key in ipairs(KEYS) do
	redis.call('SET', key, userID, 'EX', ttlSeconds)
end
return 1
`)

	holdsAllScript = redis.NewScript(`
local userID = ARGV[1]
for _, key in ipairs(KEYS) do
	if redis.call('EXISTS', key) == 0 then
		return 0
	end
	if redis.call('GET', key) ~= userID then
		return 0
	end
end
return 1
`)

	unlockAllScript = redis.NewScript(`
local userID = ARGV[1]
for _, key in ipairs(KEYS) do
	if redis.call('GET', key) == userID then
		redis.call('DEL', key)
	end
end
return 1
`)
)

// RedisSeatLockProvider implements domain.SeatLockProvider using atomic Redis Lua scripts.
type RedisSeatLockProvider struct {
	rdb *redis.Client
}

func NewRedisSeatLockProvider(rdb *redis.Client) *RedisSeatLockProvider {
	return &RedisSeatLockProvider{rdb: rdb}
}

func (p *RedisSeatLockProvider) LockAll(
	ctx context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	userID uuid.UUID,
	ttl time.Duration,
) (bool, error) {
	if p == nil || p.rdb == nil {
		return false, errors.New("redis client is nil")
	}
	if userID == uuid.Nil {
		return false, errors.New("user_id is required")
	}
	if ttl <= 0 {
		return false, errors.New("ttl must be greater than 0")
	}

	keys, err := buildSeatLockKeys(showID, seatIDs)
	if err != nil {
		return false, err
	}

	ttlSeconds := int64(math.Ceil(ttl.Seconds()))
	if ttlSeconds < 1 {
		ttlSeconds = 1
	}

	res, err := lockAllScript.Run(ctx, p.rdb, keys, userID.String(), ttlSeconds).Int()
	if err != nil {
		return false, fmt.Errorf("lock seats in redis: %w", err)
	}

	return res == 1, nil
}

func (p *RedisSeatLockProvider) HoldsAll(
	ctx context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	userID uuid.UUID,
) (bool, error) {
	if p == nil || p.rdb == nil {
		return false, errors.New("redis client is nil")
	}
	if userID == uuid.Nil {
		return false, errors.New("user_id is required")
	}

	keys, err := buildSeatLockKeys(showID, seatIDs)
	if err != nil {
		return false, err
	}

	res, err := holdsAllScript.Run(ctx, p.rdb, keys, userID.String()).Int()
	if err != nil {
		return false, fmt.Errorf("verify seat locks in redis: %w", err)
	}

	return res == 1, nil
}

func (p *RedisSeatLockProvider) UnlockAll(
	ctx context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	userID uuid.UUID,
) error {
	if p == nil || p.rdb == nil {
		return errors.New("redis client is nil")
	}
	if userID == uuid.Nil {
		return errors.New("user_id is required")
	}

	keys, err := buildSeatLockKeys(showID, seatIDs)
	if err != nil {
		return err
	}

	if err := unlockAllScript.Run(ctx, p.rdb, keys, userID.String()).Err(); err != nil {
		return fmt.Errorf("unlock seats in redis: %w", err)
	}

	return nil
}

func buildSeatLockKeys(showID uuid.UUID, seatIDs []uuid.UUID) ([]string, error) {
	if showID == uuid.Nil {
		return nil, errors.New("show_id is required")
	}
	if len(seatIDs) == 0 {
		return nil, domain.ErrEmptySeatSelection
	}

	seen := make(map[uuid.UUID]struct{}, len(seatIDs))
	keys := make([]string, 0, len(seatIDs))
	for _, seatID := range seatIDs {
		if seatID == uuid.Nil {
			return nil, errors.New("seat_ids cannot contain an empty UUID")
		}
		if _, exists := seen[seatID]; exists {
			continue
		}
		seen[seatID] = struct{}{}
		keys = append(keys, seatLockKey(showID, seatID))
	}

	return keys, nil
}

func seatLockKey(showID, seatID uuid.UUID) string {
	return fmt.Sprintf("seat:%s:%s", showID.String(), seatID.String())
}
