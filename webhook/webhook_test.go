package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func signedBody(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyWebhook(t *testing.T) {
	const secret = "test-secret"
	const body = "{ \"event\": \"TEST\" }"
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	signature := signedBody(secret, body)
	for _, tc := range []struct {
		name, signature, authorization, timestamp string
		requireTimestamp, requireSignature        bool
		want                                      error
	}{
		{"signed", signature, "", now.Format(time.RFC3339), true, true, nil},
		{"signed sha256 prefix", "sha256=" + signature, "", now.Format(time.RFC3339), true, true, nil},
		{"signed SHA256 prefix", "SHA256=" + signature, "", now.Format(time.RFC3339), true, true, nil},
		{"empty sha256 prefix", "sha256=", secret, "", false, false, ErrAuthentication},
		{"authorization fallback", "", secret, "", false, false, nil},
		{"signature takes precedence", signedBody(secret, "{}"), secret, "", false, false, ErrAuthentication},
		{"invalid hex signature", "not-hex!", "", "", false, false, ErrAuthentication},
		{"missing authentication", "", "", "", false, false, ErrAuthentication},
		{"fallback disabled", "", secret, "", false, true, ErrAuthentication},
		{"invalid timestamp", signature, "", "yesterday", false, false, ErrTimestamp},
		{"missing timestamp", signature, "", "", true, false, ErrTimestamp},
		{"old timestamp", signature, "", now.Add(-6 * time.Minute).Format(time.RFC3339), false, false, ErrTimestamp},
		{"future timestamp", signature, "", now.Add(6 * time.Minute).Format(time.RFC3339), false, false, ErrTimestamp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := make(http.Header)
			if tc.signature != "" {
				headers.Set("X-Webhook-Signature-256", tc.signature)
			}
			headers.Set("Authorization", tc.authorization)
			headers.Set("X-Webhook-Timestamp", tc.timestamp)
			v := Verifier{Secret: secret, RequireTimestamp: tc.requireTimestamp, RequireSignature: tc.requireSignature}
			if got := v.verify(headers, []byte(body), now); got != tc.want {
				t.Fatalf("Verify = %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("missing secret", func(t *testing.T) {
		if got := (Verifier{}).Verify(nil, []byte(body)); got != ErrSecret {
			t.Fatalf("Verify = %v, want %v", got, ErrSecret)
		}
	})
}

func TestWebhookHandler(t *testing.T) {
	const secret = "test-secret"
	for _, tc := range []struct {
		name, method, body, secret string
		want                       int
	}{
		{"valid", "POST", `{"event":"TEST"}`, secret, 200},
		{"invalid JSON", "POST", `{"event"`, secret, 400},
		{"invalid signature", "POST", `{"event":"TEST"}`, "wrong-secret", 401},
		{"wrong method", "GET", "", "", 405},
		{"large body", "POST", strings.Repeat("x", maxWebhookBytes+1), secret, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := Verifier{Secret: secret}.Handler(func(_ context.Context, delivery Delivery) error {
				called = true
				if string(delivery.Body) != tc.body || delivery.DeliveryID != "delivery_123" {
					t.Errorf("unexpected delivery: %+v", delivery)
				}
				return nil
			})
			req := httptest.NewRequest(tc.method, "/votes", strings.NewReader(tc.body))
			req.Header.Set("X-Webhook-Signature-256", signedBody(tc.secret, tc.body))
			req.Header.Set("X-Webhook-Delivery", "delivery_123")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.want || called != (tc.want == 200) {
				t.Fatalf("status = %d, callback called = %t, want status %d", w.Code, called, tc.want)
			}
			if tc.want == 200 {
				if ct := w.Header().Get("Content-Type"); ct != "application/json" {
					t.Fatalf("Content-Type = %q, want application/json", ct)
				}
				if w.Body.String() != "{\"received\":true}\n" {
					t.Fatalf("body = %q, want received ack", w.Body.String())
				}
			}
		})
	}

	t.Run("missing secret returns 500", func(t *testing.T) {
		h := (Verifier{}).Handler(func(context.Context, Delivery) error { return nil })
		req := httptest.NewRequest(http.MethodPost, "/votes", strings.NewReader(`{}`))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("invalid timestamp returns 400", func(t *testing.T) {
		body := `{"event":"TEST"}`
		h := Verifier{Secret: secret, RequireTimestamp: true}.Handler(func(context.Context, Delivery) error { return nil })
		req := httptest.NewRequest(http.MethodPost, "/votes", strings.NewReader(body))
		req.Header.Set("X-Webhook-Signature-256", signedBody(secret, body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("authorization fallback succeeds", func(t *testing.T) {
		h := Verifier{Secret: secret}.Handler(func(context.Context, Delivery) error { return nil })
		req := httptest.NewRequest(http.MethodPost, "/votes", strings.NewReader(`{"event":"TEST"}`))
		req.Header.Set("Authorization", secret)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
	})

	t.Run("nil handler returns 500", func(t *testing.T) {
		body := `{"event":"TEST"}`
		h := Verifier{Secret: secret}.Handler(nil)
		req := httptest.NewRequest(http.MethodPost, "/votes", strings.NewReader(body))
		req.Header.Set("X-Webhook-Signature-256", signedBody(secret, body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("callback error returns 500", func(t *testing.T) {
		body := `{"event":"TEST"}`
		h := Verifier{Secret: secret}.Handler(func(context.Context, Delivery) error {
			return errors.New("db down")
		})
		req := httptest.NewRequest(http.MethodPost, "/votes", strings.NewReader(body))
		req.Header.Set("X-Webhook-Signature-256", signedBody(secret, body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("nil request body does not panic", func(t *testing.T) {
		h := Verifier{Secret: secret}.Handler(func(context.Context, Delivery) error { return nil })
		req, err := http.NewRequest(http.MethodPost, "/votes", nil)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})
}

func TestDeliveryParseEvent(t *testing.T) {
	d := Delivery{Body: []byte(`{"event":"VOTE","type":"BOT_VOTE","vote":{"id":"v1","weight":2}}`)}
	ev, err := d.ParseEvent()
	if err != nil {
		t.Fatal(err)
	}
	if ev.Event != "VOTE" || ev.Type != "BOT_VOTE" || ev.Vote == nil || ev.Vote.ID != "v1" || ev.Vote.Weight != 2 {
		t.Fatalf("unexpected parsed event: %+v", ev)
	}

	if _, err := (Delivery{Body: []byte(`{`)}).ParseEvent(); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
