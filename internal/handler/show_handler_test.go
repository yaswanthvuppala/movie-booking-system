package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/service"
)

func openTestRedisForSSE(t *testing.T) *redis.Client {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping Redis SSE integration test in short mode")
	}

	_ = godotenv.Load("../../.env")
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Skipf("skipping Redis SSE test; Redis unavailable at %s: %v", addr, err)
	}

	t.Cleanup(func() {
		_ = rdb.Close()
	})

	return rdb
}

func readSSEEvent(t *testing.T, scanner *bufio.Scanner) (eventName, data string) {
	t.Helper()
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if eventName != "" || data != "" {
				return eventName, data
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if after, ok := strings.CutPrefix(line, "event: "); ok {
			eventName = after
		} else if after, ok := strings.CutPrefix(line, "data: "); ok {
			data = after
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("error reading SSE stream: %v", err)
	}
	t.Fatalf("SSE stream closed before complete event (event=%q, data=%q)", eventName, data)
	return "", ""
}

func TestShowHandler_StreamShowSeats_InvalidIDAndNilRedis(t *testing.T) {
	h := NewShowHandler(nil)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/shows/{id}/seats/stream", h.StreamShowSeats)

	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/shows/not-a-uuid/seats/stream", nil)
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d: %s", recBad.Code, recBad.Body.String())
	}

	reqNilRedis := httptest.NewRequest(http.MethodGet, "/api/v1/shows/"+uuid.NewString()+"/seats/stream", nil)
	recNilRedis := httptest.NewRecorder()
	mux.ServeHTTP(recNilRedis, reqNilRedis)
	if recNilRedis.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable when redis is nil, got %d: %s", recNilRedis.Code, recNilRedis.Body.String())
	}
}

func TestShowHandler_StreamShowSeats_ReceivesSeatUpdateAndCancelsCleanly(t *testing.T) {
	rdb := openTestRedisForSSE(t)
	h := NewShowHandler(rdb)

	handlerDone := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/shows/{id}/seats/stream", func(w http.ResponseWriter, r *http.Request) {
		defer close(handlerDone)
		h.StreamShowSeats(w, r)
	})

	srv := httptest.NewServer(middleware.RequestLogger(mux))
	defer srv.Close()

	client := &http.Client{}
	defer client.CloseIdleConnections()

	showID := uuid.New()
	seatID1 := uuid.New()
	seatID2 := uuid.New()
	heldUntil := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Millisecond)
	sentAt := time.Now().UTC().Truncate(time.Millisecond)

	goroutinesBefore := runtime.NumGoroutine()

	streamCtx, cancelStream := context.WithCancel(context.Background())
	defer cancelStream()

	req, err := http.NewRequestWithContext(
		streamCtx,
		http.MethodGet,
		fmt.Sprintf("%s/api/v1/shows/%s/seats/stream", srv.URL, showID),
		nil,
	)
	if err != nil {
		t.Fatalf("build SSE request: %v", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("open SSE stream: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	for header, want := range map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache",
		"Connection":        "keep-alive",
		"X-Accel-Buffering": "no",
	} {
		if got := resp.Header.Get(header); got != want {
			_ = resp.Body.Close()
			t.Fatalf("header %s = %q, want %q", header, got, want)
		}
	}

	scanner := bufio.NewScanner(resp.Body)

	// 1. Initial connected event guarantees Redis subscription is already acknowledged.
	eventName, data := readSSEEvent(t, scanner)
	if eventName != "connected" {
		_ = resp.Body.Close()
		t.Fatalf("expected initial event %q, got %q (data=%s)", "connected", eventName, data)
	}
	var connectedPayload struct {
		ShowID string `json:"show_id"`
	}
	if err := json.Unmarshal([]byte(data), &connectedPayload); err != nil {
		_ = resp.Body.Close()
		t.Fatalf("unmarshal connected payload: %v", err)
	}
	if connectedPayload.ShowID != showID.String() {
		_ = resp.Body.Close()
		t.Fatalf("connected show_id = %q, want %q", connectedPayload.ShowID, showID.String())
	}

	// 2. Publish SeatUpdateEvent directly to Redis and verify formatted SSE seat_update delivery.
	published := service.SeatUpdateEvent{
		ShowID:    showID,
		SeatIDs:   []uuid.UUID{seatID1, seatID2},
		Status:    "held",
		HeldUntil: &heldUntil,
		Timestamp: sentAt,
	}
	payloadBytes, err := json.Marshal(published)
	if err != nil {
		_ = resp.Body.Close()
		t.Fatalf("marshal seat update event: %v", err)
	}
	if err := rdb.Publish(context.Background(), service.SeatUpdatesChannel(showID), payloadBytes).Err(); err != nil {
		_ = resp.Body.Close()
		t.Fatalf("publish seat update event: %v", err)
	}

	eventName, data = readSSEEvent(t, scanner)
	if eventName != "seat_update" {
		_ = resp.Body.Close()
		t.Fatalf("expected event %q, got %q (data=%s)", "seat_update", eventName, data)
	}
	var got service.SeatUpdateEvent
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		_ = resp.Body.Close()
		t.Fatalf("unmarshal seat_update payload: %v", err)
	}
	if got.ShowID != showID || got.Status != "held" || len(got.SeatIDs) != 2 ||
		got.SeatIDs[0] != seatID1 || got.SeatIDs[1] != seatID2 ||
		got.HeldUntil == nil || !got.HeldUntil.Equal(heldUntil) ||
		!got.Timestamp.Equal(sentAt) {
		_ = resp.Body.Close()
		t.Fatalf("unexpected seat_update event: got=%+v want=%+v", got, published)
	}

	// 3. Cancel context and verify handler exits cleanly without leaking goroutines.
	cancelStream()
	_ = resp.Body.Close()

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE handler did not exit promptly after context cancellation")
	}

	client.CloseIdleConnections()
	srv.CloseClientConnections()

	deadline := time.Now().Add(2 * time.Second)
	for {
		after := runtime.NumGoroutine()
		if after <= goroutinesBefore {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutine leak detected after SSE cancellation: before=%d after=%d", goroutinesBefore, after)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestShowHandler_StreamShowSeats_SendsHeartbeat(t *testing.T) {
	rdb := openTestRedisForSSE(t)
	h := NewShowHandler(rdb)
	h.heartbeatInterval = 50 * time.Millisecond

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/shows/{id}/seats/stream", h.StreamShowSeats)

	srv := httptest.NewServer(middleware.RequestLogger(mux))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/shows/%s/seats/stream", srv.URL, uuid.New()), nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if scanner.Text() == ": heartbeat" {
			return
		}
	}
	t.Fatalf("expected heartbeat comment before stream closed (err=%v)", scanner.Err())
}
