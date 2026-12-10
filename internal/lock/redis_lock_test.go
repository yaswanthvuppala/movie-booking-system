package lock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

func openTestRedis(t *testing.T) *redis.Client {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping Redis lock integration test in short mode")
	}

	_ = godotenv.Load("../../.env")
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		PoolSize:     64,
		PoolTimeout:  10 * time.Second,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Skipf("skipping Redis lock test; Redis unavailable at %s: %v", addr, err)
	}

	t.Cleanup(func() {
		_ = rdb.Close()
	})

	return rdb
}

func cleanupSeatKeys(t *testing.T, rdb *redis.Client, showID uuid.UUID, seatIDs ...uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		keys := make([]string, 0, len(seatIDs))
		for _, seatID := range seatIDs {
			keys = append(keys, fmt.Sprintf("seat:%s:%s", showID.String(), seatID.String()))
		}
		if len(keys) > 0 {
			_ = rdb.Del(context.Background(), keys...).Err()
		}
	})
}

func TestRedisSeatLockProvider_SingleSeatContention(t *testing.T) {
	rdb := openTestRedis(t)
	provider := NewRedisSeatLockProvider(rdb)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	showID := uuid.New()
	seatID := uuid.New()
	cleanupSeatKeys(t, rdb, showID, seatID)

	const competitors = 1000
	users := make([]uuid.UUID, competitors)
	for i := range users {
		users[i] = uuid.New()
	}

	var wins int32
	var conflicts int32
	var unexpectedErrs int32
	var winnerID atomic.Value

	startCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(competitors)

	for _, uid := range users {
		userID := uid
		go func() {
			defer wg.Done()
			<-startCh

			acquired, err := provider.LockAll(ctx, showID, []uuid.UUID{seatID}, userID, 15*time.Second)
			if err != nil {
				atomic.AddInt32(&unexpectedErrs, 1)
				t.Errorf("unexpected LockAll error for user %s: %v", userID, err)
				return
			}
			if acquired {
				atomic.AddInt32(&wins, 1)
				winnerID.Store(userID)
			} else {
				atomic.AddInt32(&conflicts, 1)
			}
		}()
	}

	close(startCh)
	wg.Wait()

	if got := atomic.LoadInt32(&unexpectedErrs); got != 0 {
		t.Fatalf("expected 0 errors, got %d", got)
	}
	if got := atomic.LoadInt32(&wins); got != 1 {
		t.Fatalf("expected exactly 1 winner, got %d", got)
	}
	if got := atomic.LoadInt32(&conflicts); got != competitors-1 {
		t.Fatalf("expected %d conflicts, got %d", competitors-1, got)
	}

	winner, ok := winnerID.Load().(uuid.UUID)
	if !ok || winner == uuid.Nil {
		t.Fatalf("expected non-nil winner UUID")
	}

	holds, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatID}, winner)
	if err != nil {
		t.Fatalf("HoldsAll failed for winner: %v", err)
	}
	if !holds {
		t.Fatalf("expected winner %s to hold seat %s", winner, seatID)
	}

	otherUser := uuid.New()
	if otherUser == winner {
		otherUser = uuid.New()
	}
	holdsOther, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatID}, otherUser)
	if err != nil {
		t.Fatalf("HoldsAll failed for non-winner: %v", err)
	}
	if holdsOther {
		t.Fatalf("expected non-winner %s not to hold seat %s", otherUser, seatID)
	}
}

func TestRedisSeatLockProvider_MultiSeatAllOrNothing(t *testing.T) {
	rdb := openTestRedis(t)
	provider := NewRedisSeatLockProvider(rdb)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	showID := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()
	seatC := uuid.New()
	cleanupSeatKeys(t, rdb, showID, seatA, seatB, seatC)

	user1 := uuid.New()
	user2 := uuid.New()

	// User 1 locks seatB first.
	ok, err := provider.LockAll(ctx, showID, []uuid.UUID{seatB}, user1, 10*time.Second)
	if err != nil {
		t.Fatalf("user 1 LockAll failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected user 1 to lock seatB")
	}

	// User 2 attempts to lock [seatA, seatB, seatC]; must fail atomically with zero partial locks.
	ok, err = provider.LockAll(ctx, showID, []uuid.UUID{seatA, seatB, seatC}, user2, 10*time.Second)
	if err != nil {
		t.Fatalf("user 2 LockAll failed: %v", err)
	}
	if ok {
		t.Fatalf("expected user 2 LockAll to fail because seatB is already locked")
	}

	// Neither seatA nor seatC should exist in Redis.
	existsCount, err := rdb.Exists(ctx, seatLockKey(showID, seatA), seatLockKey(showID, seatC)).Result()
	if err != nil {
		t.Fatalf("redis Exists check failed: %v", err)
	}
	if existsCount != 0 {
		t.Fatalf("expected 0 partial locks for seatA/seatC, got %d", existsCount)
	}

	// User 1 still holds seatB, and User 2 holds nothing.
	holdsUser1, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatB}, user1)
	if err != nil {
		t.Fatalf("HoldsAll for user 1 failed: %v", err)
	}
	if !holdsUser1 {
		t.Fatalf("expected user 1 to still hold seatB")
	}

	holdsUser2, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatA, seatB, seatC}, user2)
	if err != nil {
		t.Fatalf("HoldsAll for user 2 failed: %v", err)
	}
	if holdsUser2 {
		t.Fatalf("expected user 2 not to hold any seats")
	}
}

func TestRedisSeatLockProvider_TTLExpiry(t *testing.T) {
	rdb := openTestRedis(t)
	provider := NewRedisSeatLockProvider(rdb)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	showID := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()
	cleanupSeatKeys(t, rdb, showID, seatA, seatB)

	user1 := uuid.New()
	user2 := uuid.New()

	ok, err := provider.LockAll(ctx, showID, []uuid.UUID{seatA, seatB}, user1, 1*time.Second)
	if err != nil {
		t.Fatalf("user 1 LockAll failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected user 1 to acquire lock")
	}

	holds, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatA, seatB}, user1)
	if err != nil {
		t.Fatalf("HoldsAll before expiry failed: %v", err)
	}
	if !holds {
		t.Fatalf("expected user 1 to hold locks immediately after LockAll")
	}

	time.Sleep(1200 * time.Millisecond)

	holdsAfter, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatA, seatB}, user1)
	if err != nil {
		t.Fatalf("HoldsAll after expiry failed: %v", err)
	}
	if holdsAfter {
		t.Fatalf("expected user 1 locks to be expired after TTL")
	}

	// User 2 can now acquire the same seats.
	ok, err = provider.LockAll(ctx, showID, []uuid.UUID{seatA, seatB}, user2, 5*time.Second)
	if err != nil {
		t.Fatalf("user 2 LockAll after expiry failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected user 2 to acquire seats after user 1 TTL expired")
	}
}

func TestRedisSeatLockProvider_SafeOwnershipCheckedUnlock(t *testing.T) {
	rdb := openTestRedis(t)
	provider := NewRedisSeatLockProvider(rdb)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	showID := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()
	cleanupSeatKeys(t, rdb, showID, seatA, seatB)

	user1 := uuid.New()
	user2 := uuid.New()

	// User 1 locks seatA; User 2 locks seatB.
	if ok, err := provider.LockAll(ctx, showID, []uuid.UUID{seatA}, user1, 10*time.Second); err != nil || !ok {
		t.Fatalf("user 1 LockAll seatA failed: ok=%v err=%v", ok, err)
	}
	if ok, err := provider.LockAll(ctx, showID, []uuid.UUID{seatB}, user2, 10*time.Second); err != nil || !ok {
		t.Fatalf("user 2 LockAll seatB failed: ok=%v err=%v", ok, err)
	}

	// User 1 calls UnlockAll on both [seatA, seatB]; only seatA should be released.
	if err := provider.UnlockAll(ctx, showID, []uuid.UUID{seatA, seatB}, user1); err != nil {
		t.Fatalf("user 1 UnlockAll failed: %v", err)
	}

	holdsUser1, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatA}, user1)
	if err != nil {
		t.Fatalf("HoldsAll seatA failed: %v", err)
	}
	if holdsUser1 {
		t.Fatalf("expected user 1 seatA lock to be released")
	}

	holdsUser2, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatB}, user2)
	if err != nil {
		t.Fatalf("HoldsAll seatB failed: %v", err)
	}
	if !holdsUser2 {
		t.Fatalf("expected user 2 seatB lock to remain intact after user 1 UnlockAll")
	}

	// User 2 safely unlocks their own seatB.
	if err := provider.UnlockAll(ctx, showID, []uuid.UUID{seatB}, user2); err != nil {
		t.Fatalf("user 2 UnlockAll failed: %v", err)
	}

	holdsUser2After, err := provider.HoldsAll(ctx, showID, []uuid.UUID{seatB}, user2)
	if err != nil {
		t.Fatalf("HoldsAll seatB after unlock failed: %v", err)
	}
	if holdsUser2After {
		t.Fatalf("expected user 2 seatB lock to be released")
	}
}

func TestRedisSeatLockProvider_ValidationAndKeyBuilding(t *testing.T) {
	ctx := context.Background()
	showID := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()
	userID := uuid.New()

	nilProvider := NewRedisSeatLockProvider(nil)
	if _, err := nilProvider.LockAll(ctx, showID, []uuid.UUID{seatA}, userID, time.Second); err == nil {
		t.Fatalf("expected error for nil redis client on LockAll")
	}
	if _, err := nilProvider.HoldsAll(ctx, showID, []uuid.UUID{seatA}, userID); err == nil {
		t.Fatalf("expected error for nil redis client on HoldsAll")
	}
	if err := nilProvider.UnlockAll(ctx, showID, []uuid.UUID{seatA}, userID); err == nil {
		t.Fatalf("expected error for nil redis client on UnlockAll")
	}

	// Dummy non-nil client (not dialed because validation fails before Redis calls).
	dummyRDB := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	defer dummyRDB.Close()
	provider := NewRedisSeatLockProvider(dummyRDB)

	if _, err := provider.LockAll(ctx, showID, nil, userID, time.Second); !errors.Is(err, domain.ErrEmptySeatSelection) {
		t.Fatalf("expected ErrEmptySeatSelection, got %v", err)
	}
	if _, err := provider.LockAll(ctx, showID, []uuid.UUID{seatA}, userID, 0); err == nil {
		t.Fatalf("expected error for zero TTL")
	}
	if _, err := provider.LockAll(ctx, showID, []uuid.UUID{seatA}, uuid.Nil, time.Second); err == nil {
		t.Fatalf("expected error for nil userID")
	}
	if _, err := provider.HoldsAll(ctx, uuid.Nil, []uuid.UUID{seatA}, userID); err == nil {
		t.Fatalf("expected error for nil showID")
	}
	if err := provider.UnlockAll(ctx, showID, []uuid.UUID{uuid.Nil}, userID); err == nil {
		t.Fatalf("expected error for nil seatID")
	}

	keys, err := buildSeatLockKeys(showID, []uuid.UUID{seatA, seatB, seatA})
	if err != nil {
		t.Fatalf("buildSeatLockKeys failed: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("expected 2 deduplicated keys, got %d", len(keys))
	}
	if keys[0] != fmt.Sprintf("seat:%s:%s", showID, seatA) || keys[1] != fmt.Sprintf("seat:%s:%s", showID, seatB) {
		t.Fatalf("unexpected key format: %v", keys)
	}
}

