package handler

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/payment"
	"movie-booking-system/internal/service"
)

type fakePaymentRepo struct {
	paymentsByKey map[string]*domain.Payment
	lastWebhook   *domain.WebhookResult
}

func newFakePaymentRepo() *fakePaymentRepo {
	return &fakePaymentRepo{paymentsByKey: make(map[string]*domain.Payment)}
}

func (r *fakePaymentRepo) CreateOrGetIdempotentPayment(_ context.Context, _ uuid.UUID, bookingID uuid.UUID, key string) (*domain.Payment, bool, error) {
	if p, ok := r.paymentsByKey[key]; ok {
		if p.BookingID != bookingID {
			return nil, false, domain.ErrIdempotencyKeyConflict
		}
		copyP := *p
		return &copyP, false, nil
	}
	p := &domain.Payment{
		ID:             uuid.New(),
		BookingID:      bookingID,
		IdempotencyKey: key,
		Amount:         500,
		Status:         domain.PaymentStatusInitiated,
		CreatedAt:      time.Now().UTC(),
	}
	r.paymentsByKey[key] = p
	copyP := *p
	return &copyP, true, nil
}

func (r *fakePaymentRepo) UpdateGatewayRef(_ context.Context, paymentID uuid.UUID, ref string) (*domain.Payment, error) {
	for _, p := range r.paymentsByKey {
		if p.ID == paymentID {
			p.GatewayRef = ref
			copyP := *p
			return &copyP, nil
		}
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *fakePaymentRepo) MarkPaymentFailed(_ context.Context, paymentID uuid.UUID) (*domain.Payment, error) {
	for _, p := range r.paymentsByKey {
		if p.ID == paymentID {
			p.Status = domain.PaymentStatusFailed
			copyP := *p
			return &copyP, nil
		}
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *fakePaymentRepo) ProcessPaymentWebhook(_ context.Context, _ domain.PaymentWebhookPayload) (*domain.WebhookResult, error) {
	return r.lastWebhook, nil
}

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestPaymentHandler_IdempotencyAndHMAC(t *testing.T) {
	const webhookSecret = "test-webhook-secret"

	repo := newFakePaymentRepo()
	gw := payment.NewMockPaymentGateway()
	svc := service.NewPaymentService(repo, gw, nil, nil, webhookSecret)
	h := NewPaymentHandler(svc)

	authSvc := service.NewAuthService(nil, "test-jwt-secret")
	userID := uuid.New()
	bookingID := uuid.New()
	token := mustSignTestToken(t, authSvc, userID, domain.RoleCustomer)

	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/bookings/{id}/payment", middleware.RequireAuth(authSvc)(http.HandlerFunc(h.InitiatePayment)))
	mux.HandleFunc("POST /api/v1/webhooks/payment", h.HandleWebhook)

	// 1. Missing Idempotency-Key returns 400.
	reqMissing := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+bookingID.String()+"/payment", nil)
	reqMissing.Header.Set("Authorization", "Bearer "+token)
	recMissing := httptest.NewRecorder()
	mux.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when Idempotency-Key missing, got %d", recMissing.Code)
	}

	// 2. First InitiatePayment returns 201 Created and calls gateway once.
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+bookingID.String()+"/payment", nil)
	req1.Header.Set("Authorization", "Bearer "+token)
	req1.Header.Set("Idempotency-Key", "idem-123")
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec1.Code, rec1.Body.String())
	}

	// 3. Retry with same Idempotency-Key returns 200 OK with same payment ID and no second gateway charge.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+bookingID.String()+"/payment", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Idempotency-Key", "idem-123")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on idempotent retry, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if len(gw.ChargeCalls()) != 1 {
		t.Fatalf("expected exactly 1 gateway InitiateCharge call, got %d", len(gw.ChargeCalls()))
	}

	var resp1, resp2 struct {
		Payment domain.Payment `json:"payment"`
		Created bool           `json:"created"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp1.Payment.ID != resp2.Payment.ID || !resp1.Created || resp2.Created {
		t.Fatalf("idempotent response mismatch: resp1=%+v resp2=%+v", resp1, resp2)
	}

	// 4. Webhook with invalid signature returns 401.
	bodyBytes, _ := json.Marshal(domain.PaymentWebhookPayload{
		PaymentID: resp1.Payment.ID,
		Status:    domain.PaymentStatusSucceeded,
	})
	reqBadSig := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(bodyBytes))
	reqBadSig.Header.Set("X-Webhook-Signature", "deadbeef")
	recBadSig := httptest.NewRecorder()
	mux.ServeHTTP(recBadSig, reqBadSig)
	if recBadSig.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid webhook signature, got %d", recBadSig.Code)
	}

	// 5. Webhook with valid HMAC-SHA256 signature returns 200.
	repo.lastWebhook = &domain.WebhookResult{
		Payment:           &resp1.Payment,
		BookingStatus:     domain.BookingStatusConfirmed,
		OutboxEventPlaced: true,
	}
	reqGoodSig := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(bodyBytes))
	reqGoodSig.Header.Set("X-Webhook-Signature", "sha256="+signBody(webhookSecret, bodyBytes))
	recGoodSig := httptest.NewRecorder()
	mux.ServeHTTP(recGoodSig, reqGoodSig)
	if recGoodSig.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid webhook signature, got %d: %s", recGoodSig.Code, recGoodSig.Body.String())
	}
}

func TestPaymentHandler_VerifyPaymentCallback(t *testing.T) {
	const keySecret = "rzp_handler_key_secret"
	repo := newFakePaymentRepo()
	gw := payment.NewRazorpayGateway("rzp_test_key", keySecret, "")
	svc := service.NewPaymentService(repo, gw, nil, nil, "")
	h := NewPaymentHandler(svc)

	authSvc := service.NewAuthService(nil, "test-jwt-secret")
	userID := uuid.New()
	token := mustSignTestToken(t, authSvc, userID, domain.RoleCustomer)

	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/payments/verify", middleware.RequireAuth(authSvc)(middleware.RequireRoles(domain.RoleCustomer)(http.HandlerFunc(h.VerifyPaymentCallback))))

	const orderID = "order_Verify123"
	const paymentID = "pay_Verify456"
	validSig := signBody(keySecret, []byte(orderID+"|"+paymentID))

	// 1. Valid callback signature returns 200 OK.
	goodBody, _ := json.Marshal(domain.CheckoutVerifyRequest{
		RazorpayOrderID:   orderID,
		RazorpayPaymentID: paymentID,
		RazorpaySignature: validSig,
	})
	reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/payments/verify", bytes.NewReader(goodBody))
	reqGood.Header.Set("Authorization", "Bearer "+token)
	reqGood.Header.Set("Content-Type", "application/json")
	recGood := httptest.NewRecorder()
	mux.ServeHTTP(recGood, reqGood)
	if recGood.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for valid checkout signature, got %d: %s", recGood.Code, recGood.Body.String())
	}

	var resp domain.CheckoutVerifyResponse
	if err := json.Unmarshal(recGood.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal verify response: %v", err)
	}
	if !resp.Verified || resp.OrderID != orderID || resp.PaymentID != paymentID {
		t.Fatalf("unexpected verify response: %+v", resp)
	}

	// 2. Invalid signature returns 401 Unauthorized.
	badBody, _ := json.Marshal(domain.CheckoutVerifyRequest{
		RazorpayOrderID:   orderID,
		RazorpayPaymentID: paymentID,
		RazorpaySignature: "tampered_signature",
	})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/payments/verify", bytes.NewReader(badBody))
	reqBad.Header.Set("Authorization", "Bearer "+token)
	reqBad.Header.Set("Content-Type", "application/json")
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for invalid signature, got %d: %s", recBad.Code, recBad.Body.String())
	}

	// 3. Missing required fields returns 400 Bad Request.
	missingBody := []byte(`{"razorpay_order_id":"order_1"}`)
	reqMissing := httptest.NewRequest(http.MethodPost, "/api/v1/payments/verify", bytes.NewReader(missingBody))
	reqMissing.Header.Set("Authorization", "Bearer "+token)
	reqMissing.Header.Set("Content-Type", "application/json")
	recMissing := httptest.NewRecorder()
	mux.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for missing fields, got %d: %s", recMissing.Code, recMissing.Body.String())
	}
}

func mustSignTestToken(t *testing.T, _ *service.AuthService, userID uuid.UUID, role domain.Role) string {
	t.Helper()
	// Use AuthService.Register/Login via a tiny in-memory repo to generate a valid JWT.
	userRepo := &memUserRepo{users: make(map[string]*domain.User)}
	svc := service.NewAuthService(userRepo, "test-jwt-secret")
	u := &domain.User{
		ID:           userID,
		Name:         "Tester",
		Email:        userID.String() + "@test.local",
		PasswordHash: "$2a$04$invalidhashjustforsigning",
		Role:         role,
	}
	userRepo.users[u.Email] = u
	_, tok, err := svc.Register(context.Background(), "Tester", "other_"+userID.String()+"@test.local", "password123", role)
	if err != nil {
		t.Fatalf("failed to issue test jwt: %v", err)
	}
	return tok
}

type memUserRepo struct {
	users map[string]*domain.User
}

func (m *memUserRepo) Create(_ context.Context, u *domain.User) error {
	u.ID = uuid.New()
	m.users[u.Email] = u
	return nil
}

func (m *memUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	u, ok := m.users[email]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	return u, nil
}

func (m *memUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (m *memUserRepo) GetByGoogleSub(_ context.Context, googleSub string) (*domain.User, error) {
	for _, u := range m.users {
		if u.GoogleSub != nil && *u.GoogleSub == googleSub {
			return u, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (m *memUserRepo) LinkGoogleAccount(_ context.Context, id uuid.UUID, googleSub string) (*domain.User, error) {
	u, err := m.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if u.GoogleSub != nil && *u.GoogleSub != googleSub {
		return nil, domain.ErrGoogleAccountConflict
	}
	sub := googleSub
	u.GoogleSub = &sub
	u.EmailVerified = true
	return u, nil
}

func (m *memUserRepo) MarkEmailVerified(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, err := m.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	u.EmailVerified = true
	return u, nil
}

func (m *memUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, name string, _ *string) (*domain.User, error) {
	u, err := m.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	u.Name = name
	return u, nil
}
