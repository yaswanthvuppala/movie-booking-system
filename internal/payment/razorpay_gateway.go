package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

const (
	defaultRazorpayBaseURL = "https://api.razorpay.com"
	defaultRazorpayTimeout = 10 * time.Second
	maxRazorpayRespBytes   = 1 << 20 // 1 MB
)

var _ domain.PaymentGateway = (*RazorpayGateway)(nil)

// RazorpayGateway implements domain.PaymentGateway against Razorpay's REST API.
type RazorpayGateway struct {
	keyID         string
	keySecret     string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

type razorpayOrderRequest struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Receipt  string `json:"receipt"`
}

type razorpayOrderResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type razorpayRefundRequest struct {
	Amount int64 `json:"amount"`
}

type razorpayRefundResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type razorpayErrorResponse struct {
	Error struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"error"`
}

// NewRazorpayGateway constructs a RazorpayGateway using Go's standard net/http client with a 10-second timeout.
func NewRazorpayGateway(keyID, keySecret, webhookSecret string) *RazorpayGateway {
	return newRazorpayGatewayWithClient(keyID, keySecret, webhookSecret, defaultRazorpayBaseURL, nil)
}

func newRazorpayGatewayWithClient(
	keyID, keySecret, webhookSecret, baseURL string,
	client *http.Client,
) *RazorpayGateway {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultRazorpayBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: defaultRazorpayTimeout}
	}
	return &RazorpayGateway{
		keyID:         strings.TrimSpace(keyID),
		keySecret:     strings.TrimSpace(keySecret),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       strings.TrimRight(baseURL, "/"),
		client:        client,
	}
}

// InitiateCharge creates a Razorpay Order in paise and returns the Razorpay order ID (order_...) as GatewayRef.
func (g *RazorpayGateway) InitiateCharge(ctx context.Context, req domain.ChargeRequest) (*domain.ChargeResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Amount <= 0 {
		return nil, errors.New("charge amount must be positive")
	}

	receipt := strings.TrimSpace(req.IdempotencyKey)
	if receipt == "" {
		return nil, errors.New("idempotency key is required for razorpay order receipt")
	}

	currency := strings.TrimSpace(req.Currency)
	if currency == "" {
		currency = "INR"
	}

	payload := razorpayOrderRequest{
		Amount:   rupeesToPaise(req.Amount),
		Currency: currency,
		Receipt:  receipt,
	}

	var orderResp razorpayOrderResponse
	if err := g.doJSONRequest(ctx, http.MethodPost, "/v1/orders", payload, nil, &orderResp); err != nil {
		return nil, err
	}
	if strings.TrimSpace(orderResp.ID) == "" {
		return nil, errors.New("razorpay order response missing id")
	}

	return &domain.ChargeResponse{
		GatewayRef: orderResp.ID,
		Status:     domain.PaymentStatusInitiated,
	}, nil
}

// Refund triggers an automatic Razorpay refund for the specified gateway payment ID.
func (g *RazorpayGateway) Refund(ctx context.Context, req domain.RefundRequest) (*domain.RefundResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	paymentID := strings.TrimSpace(req.GatewayRef)
	if paymentID == "" {
		return nil, errors.New("gateway payment id is required for razorpay refund")
	}
	if req.Amount < 0 {
		return nil, errors.New("refund amount cannot be negative")
	}

	var body any
	if req.Amount > 0 {
		body = razorpayRefundRequest{
			Amount: rupeesToPaise(req.Amount),
		}
	}

	var extraHeaders map[string]string
	if req.PaymentID != uuid.Nil {
		extraHeaders = map[string]string{
			"X-Refund-Idempotency": req.PaymentID.String(),
		}
	}

	endpoint := fmt.Sprintf("/v1/payments/%s/refund", url.PathEscape(paymentID))
	var refundResp razorpayRefundResponse
	if err := g.doJSONRequest(ctx, http.MethodPost, endpoint, body, extraHeaders, &refundResp); err != nil {
		return nil, err
	}
	if strings.TrimSpace(refundResp.ID) == "" {
		return nil, errors.New("razorpay refund response missing id")
	}

	return &domain.RefundResponse{
		RefundRef: refundResp.ID,
		Status:    domain.PaymentStatusRefunded,
	}, nil
}

// VerifyWebhookSignature validates a Razorpay webhook HMAC-SHA256 signature against RAZORPAY_WEBHOOK_SECRET.
func (g *RazorpayGateway) VerifyWebhookSignature(rawBody []byte, signature string) bool {
	if g.webhookSecret == "" {
		return false
	}

	sig := strings.TrimSpace(signature)
	sig = strings.TrimPrefix(sig, "sha256=")
	sig = strings.ToLower(sig)
	if sig == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(g.webhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(sig))
}

// VerifyCheckoutSignature validates Razorpay Standard Checkout's callback signature:
// HMAC-SHA256(orderID + "|" + paymentID, RAZORPAY_KEY_SECRET).
func (g *RazorpayGateway) VerifyCheckoutSignature(orderID, paymentID, signature string) bool {
	orderID = strings.TrimSpace(orderID)
	paymentID = strings.TrimSpace(paymentID)
	sig := strings.ToLower(strings.TrimSpace(signature))
	if g.keySecret == "" || orderID == "" || paymentID == "" || sig == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(g.keySecret))
	mac.Write([]byte(orderID + "|" + paymentID))
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(sig))
}

func (g *RazorpayGateway) doJSONRequest(
	ctx context.Context,
	method, endpoint string,
	reqBody any,
	extraHeaders map[string]string,
	respOut any,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if g.keyID == "" || g.keySecret == "" {
		return errors.New("razorpay credentials are not configured")
	}

	var bodyReader io.Reader
	if reqBody != nil {
		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal razorpay request: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, g.baseURL+endpoint, bodyReader)
	if err != nil {
		return fmt.Errorf("build razorpay request: %w", err)
	}
	httpReq.SetBasicAuth(g.keyID, g.keySecret)
	httpReq.Header.Set("Accept", "application/json")
	if reqBody != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		httpReq.Header.Set(k, v)
	}

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("razorpay request failed: %w", err)
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxRazorpayRespBytes))
	if err != nil {
		return fmt.Errorf("read razorpay response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var errResp razorpayErrorResponse
		if json.Unmarshal(rawResp, &errResp) == nil && (errResp.Error.Description != "" || errResp.Error.Code != "") {
			if errResp.Error.Code != "" {
				return fmt.Errorf("razorpay API error (%d %s): %s", resp.StatusCode, errResp.Error.Code, errResp.Error.Description)
			}
			return fmt.Errorf("razorpay API error (%d): %s", resp.StatusCode, errResp.Error.Description)
		}
		return fmt.Errorf("razorpay API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}

	if respOut != nil && len(rawResp) > 0 {
		if err := json.Unmarshal(rawResp, respOut); err != nil {
			return fmt.Errorf("decode razorpay response: %w", err)
		}
	}

	return nil
}

func rupeesToPaise(amount float64) int64 {
	return int64(math.Round(amount * 100))
}
