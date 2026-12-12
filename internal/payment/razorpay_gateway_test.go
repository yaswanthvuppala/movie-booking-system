package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

func TestNewRazorpayGateway_DefaultTimeout(t *testing.T) {
	gw := NewRazorpayGateway("rzp_test_key", "rzp_test_secret", "whsec_test")
	if gw.client == nil {
		t.Fatal("expected non-nil http.Client")
	}
	if gw.client.Timeout != 10*time.Second {
		t.Fatalf("expected 10s client timeout, got %v", gw.client.Timeout)
	}
	if gw.baseURL != defaultRazorpayBaseURL {
		t.Fatalf("expected baseURL %q, got %q", defaultRazorpayBaseURL, gw.baseURL)
	}
}

func TestRazorpayGateway_InitiateCharge(t *testing.T) {
	t.Run("creates order in paise with basic auth and returns order id", func(t *testing.T) {
		var gotMethod, gotPath, gotUser, gotPass, gotContentType string
		var gotBody map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotUser, gotPass, _ = r.BasicAuth()
			gotContentType = r.Header.Get("Content-Type")

			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if err := json.Unmarshal(raw, &gotBody); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"order_TestOrder123","entity":"order","amount":1999,"currency":"INR","receipt":"idem-1999","status":"created"}`))
		}))
		defer srv.Close()

		gw := newRazorpayGatewayWithClient("rzp_test_key", "rzp_test_secret", "", srv.URL, srv.Client())
		resp, err := gw.InitiateCharge(context.Background(), domain.ChargeRequest{
			Amount:         19.99,
			IdempotencyKey: "idem-1999",
		})
		if err != nil {
			t.Fatalf("InitiateCharge returned unexpected error: %v", err)
		}

		if gotMethod != http.MethodPost || gotPath != "/v1/orders" {
			t.Fatalf("expected POST /v1/orders, got %s %s", gotMethod, gotPath)
		}
		if gotUser != "rzp_test_key" || gotPass != "rzp_test_secret" {
			t.Fatalf("unexpected basic auth credentials: %q / %q", gotUser, gotPass)
		}
		if gotContentType != "application/json" {
			t.Fatalf("expected Content-Type application/json, got %q", gotContentType)
		}
		if gotBody["amount"] != float64(1999) {
			t.Fatalf("expected amount 1999 paise, got %v", gotBody["amount"])
		}
		if gotBody["currency"] != "INR" {
			t.Fatalf("expected currency INR, got %v", gotBody["currency"])
		}
		if gotBody["receipt"] != "idem-1999" {
			t.Fatalf("expected receipt idem-1999, got %v", gotBody["receipt"])
		}
		if resp.GatewayRef != "order_TestOrder123" {
			t.Fatalf("expected GatewayRef order_TestOrder123, got %q", resp.GatewayRef)
		}
		if resp.Status != domain.PaymentStatusInitiated {
			t.Fatalf("expected status %q, got %q", domain.PaymentStatusInitiated, resp.Status)
		}
	})

	t.Run("propagates razorpay error response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"BAD_REQUEST_ERROR","description":"The amount must be at least INR 1.00"}}`))
		}))
		defer srv.Close()

		gw := newRazorpayGatewayWithClient("rzp_test_key", "rzp_test_secret", "", srv.URL, srv.Client())
		_, err := gw.InitiateCharge(context.Background(), domain.ChargeRequest{
			Amount:         0.50,
			IdempotencyKey: "idem-low",
		})
		if err == nil || !strings.Contains(err.Error(), "BAD_REQUEST_ERROR") {
			t.Fatalf("expected BAD_REQUEST_ERROR error, got %v", err)
		}
	})

	t.Run("propagates context cancellation", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(150 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		gw := newRazorpayGatewayWithClient("rzp_test_key", "rzp_test_secret", "", srv.URL, srv.Client())
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		_, err := gw.InitiateCharge(ctx, domain.ChargeRequest{
			Amount:         350,
			IdempotencyKey: "idem-timeout",
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	})

	t.Run("validates inputs before making HTTP call", func(t *testing.T) {
		gw := NewRazorpayGateway("rzp_test_key", "rzp_test_secret", "")
		if _, err := gw.InitiateCharge(context.Background(), domain.ChargeRequest{Amount: 0, IdempotencyKey: "k"}); err == nil {
			t.Fatal("expected error for non-positive amount")
		}
		if _, err := gw.InitiateCharge(context.Background(), domain.ChargeRequest{Amount: 100, IdempotencyKey: ""}); err == nil {
			t.Fatal("expected error for missing idempotency key")
		}
	})
}

func TestRazorpayGateway_Refund(t *testing.T) {
	t.Run("sends POST refund with basic auth, idempotency header, and amount in paise", func(t *testing.T) {
		var gotMethod, gotPath, gotUser, gotPass, gotIdemHeader string
		var gotBody map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotUser, gotPass, _ = r.BasicAuth()
			gotIdemHeader = r.Header.Get("X-Refund-Idempotency")

			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if err := json.Unmarshal(raw, &gotBody); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"rfnd_TestRefund123","entity":"refund","payment_id":"pay_ABC123","amount":35000,"status":"processed"}`))
		}))
		defer srv.Close()

		paymentID := uuid.New()
		gw := newRazorpayGatewayWithClient("rzp_test_key", "rzp_test_secret", "", srv.URL, srv.Client())
		resp, err := gw.Refund(context.Background(), domain.RefundRequest{
			PaymentID:  paymentID,
			GatewayRef: "pay_ABC123",
			Amount:     350,
			Reason:     "seat_lock_expired_mid_payment",
		})
		if err != nil {
			t.Fatalf("Refund returned unexpected error: %v", err)
		}

		if gotMethod != http.MethodPost || gotPath != "/v1/payments/pay_ABC123/refund" {
			t.Fatalf("expected POST /v1/payments/pay_ABC123/refund, got %s %s", gotMethod, gotPath)
		}
		if gotUser != "rzp_test_key" || gotPass != "rzp_test_secret" {
			t.Fatalf("unexpected basic auth credentials: %q / %q", gotUser, gotPass)
		}
		if gotIdemHeader != paymentID.String() {
			t.Fatalf("expected X-Refund-Idempotency %q, got %q", paymentID.String(), gotIdemHeader)
		}
		if gotBody["amount"] != float64(35000) {
			t.Fatalf("expected amount 35000 paise, got %v", gotBody["amount"])
		}
		if resp.RefundRef != "rfnd_TestRefund123" {
			t.Fatalf("expected RefundRef rfnd_TestRefund123, got %q", resp.RefundRef)
		}
		if resp.Status != domain.PaymentStatusRefunded {
			t.Fatalf("expected status %q, got %q", domain.PaymentStatusRefunded, resp.Status)
		}
	})

	t.Run("handles full refund when amount is zero and validates missing payment id", func(t *testing.T) {
		var gotBodyLen int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			gotBodyLen = len(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"rfnd_Full123","status":"processed"}`))
		}))
		defer srv.Close()

		gw := newRazorpayGatewayWithClient("rzp_test_key", "rzp_test_secret", "", srv.URL, srv.Client())
		if _, err := gw.Refund(context.Background(), domain.RefundRequest{GatewayRef: ""}); err == nil {
			t.Fatal("expected error when GatewayRef is empty")
		}

		resp, err := gw.Refund(context.Background(), domain.RefundRequest{GatewayRef: "pay_Full"})
		if err != nil {
			t.Fatalf("full refund failed: %v", err)
		}
		if gotBodyLen != 0 {
			t.Fatalf("expected empty body for full refund when amount is 0, got %d bytes", gotBodyLen)
		}
		if resp.RefundRef != "rfnd_Full123" {
			t.Fatalf("expected rfnd_Full123, got %q", resp.RefundRef)
		}
	})
}

func TestRazorpayGateway_VerifyWebhookSignature(t *testing.T) {
	const secret = "rzp_whsec_test_123"
	gw := NewRazorpayGateway("rzp_test_key", "rzp_test_secret", secret)
	rawBody := []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_123"}}}}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	validHex := hex.EncodeToString(mac.Sum(nil))

	if !gw.VerifyWebhookSignature(rawBody, validHex) {
		t.Fatal("expected valid raw hex signature to verify")
	}
	if !gw.VerifyWebhookSignature(rawBody, "sha256="+strings.ToUpper(validHex)) {
		t.Fatal("expected valid sha256= prefixed signature to verify")
	}
	if gw.VerifyWebhookSignature([]byte(`{"tampered":true}`), validHex) {
		t.Fatal("expected tampered body to fail verification")
	}
	if gw.VerifyWebhookSignature(rawBody, "deadbeef") {
		t.Fatal("expected invalid signature to fail verification")
	}
	if gw.VerifyWebhookSignature(rawBody, "") {
		t.Fatal("expected empty signature to fail verification")
	}

	noSecretGw := NewRazorpayGateway("rzp_test_key", "rzp_test_secret", "")
	if noSecretGw.VerifyWebhookSignature(rawBody, validHex) {
		t.Fatal("expected empty webhook secret to fail verification")
	}
}

func TestRazorpayGateway_VerifyCheckoutSignature(t *testing.T) {
	const keySecret = "rzp_test_key_secret"
	gw := NewRazorpayGateway("rzp_test_key", keySecret, "")

	const orderID = "order_Test123"
	const paymentID = "pay_Test456"
	mac := hmac.New(sha256.New, []byte(keySecret))
	mac.Write([]byte(orderID + "|" + paymentID))
	validSig := hex.EncodeToString(mac.Sum(nil))

	if !gw.VerifyCheckoutSignature(orderID, paymentID, validSig) {
		t.Fatal("expected valid checkout signature to verify")
	}
	if !gw.VerifyCheckoutSignature(" "+orderID+" ", paymentID, strings.ToUpper(validSig)) {
		t.Fatal("expected uppercase/trimmed checkout signature to verify")
	}
	if gw.VerifyCheckoutSignature("order_Tampered", paymentID, validSig) {
		t.Fatal("expected tampered orderID to fail verification")
	}
	if gw.VerifyCheckoutSignature(orderID, "pay_Tampered", validSig) {
		t.Fatal("expected tampered paymentID to fail verification")
	}
	if gw.VerifyCheckoutSignature(orderID, paymentID, "deadbeef") {
		t.Fatal("expected invalid signature to fail verification")
	}
	if gw.VerifyCheckoutSignature("", paymentID, validSig) || gw.VerifyCheckoutSignature(orderID, "", validSig) || gw.VerifyCheckoutSignature(orderID, paymentID, "") {
		t.Fatal("expected empty fields to fail verification")
	}

	noSecretGw := NewRazorpayGateway("rzp_test_key", "", "")
	if noSecretGw.VerifyCheckoutSignature(orderID, paymentID, validSig) {
		t.Fatal("expected empty key secret to fail verification")
	}
}
