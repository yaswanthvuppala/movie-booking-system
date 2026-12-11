package payment

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

var _ domain.PaymentGateway = (*MockPaymentGateway)(nil)

// MockPaymentGateway is an in-memory, thread-safe mock gateway for local development and tests.
type MockPaymentGateway struct {
	mu           sync.Mutex
	charges      map[string]*domain.ChargeResponse
	chargeCalls  []domain.ChargeRequest
	refundCalls  []domain.RefundRequest
	ChargeErr    error
	RefundErr    error
}

func NewMockPaymentGateway() *MockPaymentGateway {
	return &MockPaymentGateway{
		charges: make(map[string]*domain.ChargeResponse),
	}
}

func (g *MockPaymentGateway) InitiateCharge(ctx context.Context, req domain.ChargeRequest) (*domain.ChargeResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Amount < 0 {
		return nil, errors.New("charge amount cannot be negative")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.ChargeErr != nil {
		return nil, g.ChargeErr
	}

	g.chargeCalls = append(g.chargeCalls, req)

	if existing, ok := g.charges[req.IdempotencyKey]; ok {
		copyResp := *existing
		return &copyResp, nil
	}

	resp := &domain.ChargeResponse{
		GatewayRef: fmt.Sprintf("mock_chg_%s", uuid.NewString()[:12]),
		Status:     domain.PaymentStatusInitiated,
	}
	g.charges[req.IdempotencyKey] = resp

	copyResp := *resp
	return &copyResp, nil
}

func (g *MockPaymentGateway) Refund(ctx context.Context, req domain.RefundRequest) (*domain.RefundResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Amount < 0 {
		return nil, errors.New("refund amount cannot be negative")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.RefundErr != nil {
		return nil, g.RefundErr
	}

	g.refundCalls = append(g.refundCalls, req)

	return &domain.RefundResponse{
		RefundRef: fmt.Sprintf("mock_ref_%s", uuid.NewString()[:12]),
		Status:    domain.PaymentStatusRefunded,
	}, nil
}

func (g *MockPaymentGateway) ChargeCalls() []domain.ChargeRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]domain.ChargeRequest, len(g.chargeCalls))
	copy(out, g.chargeCalls)
	return out
}

func (g *MockPaymentGateway) RefundCalls() []domain.RefundRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]domain.RefundRequest, len(g.refundCalls))
	copy(out, g.refundCalls)
	return out
}
