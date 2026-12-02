// Package webhook provides HTTP verification and event types for DiscordBots.in
// vote webhooks.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	ErrSecret         = errors.New("discordbots: webhook secret is required")
	ErrTimestamp      = errors.New("discordbots: invalid webhook timestamp")
	ErrAuthentication = errors.New("discordbots: invalid webhook credentials")
)

const maxWebhookBytes = 1 << 20

type Verifier struct {
	Secret           string
	RequireTimestamp bool
	// RequireSignature disables the plain-secret Authorization fallback.
	RequireSignature bool
}

// Verify checks the raw body and rejects timestamps more than five minutes
// from now. If a signature is supplied, that signature must validate.
func (v Verifier) Verify(headers http.Header, rawBody []byte) error {
	return v.verify(headers, rawBody, time.Now())
}

func (v Verifier) verify(headers http.Header, rawBody []byte, now time.Time) error {
	if v.Secret == "" {
		return ErrSecret
	}
	if timestamp := headers.Get("X-Webhook-Timestamp"); timestamp != "" {
		sent, err := time.Parse(time.RFC3339, timestamp)
		if err != nil || now.Sub(sent).Abs() > 5*time.Minute {
			return ErrTimestamp
		}
	} else if v.RequireTimestamp {
		return ErrTimestamp
	}

	if headers.Values("X-Webhook-Signature-256") != nil {
		rawSig := strings.TrimSpace(headers.Get("X-Webhook-Signature-256"))
		if len(rawSig) >= 7 && strings.EqualFold(rawSig[:7], "sha256=") {
			rawSig = rawSig[7:]
		}
		signature, err := hex.DecodeString(rawSig)
		if err != nil {
			return ErrAuthentication
		}
		mac := hmac.New(sha256.New, []byte(v.Secret))
		mac.Write(rawBody)
		if !hmac.Equal(mac.Sum(nil), signature) {
			return ErrAuthentication
		}
		return nil
	}
	if v.RequireSignature || subtle.ConstantTimeCompare([]byte(headers.Get("Authorization")), []byte(v.Secret)) != 1 {
		return ErrAuthentication
	}
	return nil
}

type Delivery struct {
	Body       json.RawMessage
	DeliveryID string
}

func (d Delivery) ParseEvent() (Event, error) {
	var event Event
	if err := json.Unmarshal(d.Body, &event); err != nil {
		return Event{}, err
	}
	return event, nil
}

// Handler wraps a callback in a POST endpoint that verifies and parses the
// incoming JSON. It writes 500 if the callback returns an error.
func (v Verifier) Handler(handle func(context.Context, Delivery) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		bodyReader := r.Body
		if bodyReader == nil {
			bodyReader = http.NoBody
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, bodyReader, maxWebhookBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "webhook body too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "could not read webhook body", http.StatusBadRequest)
			}
			return
		}
		switch err := v.Verify(r.Header, body); {
		case err == nil:
		case errors.Is(err, ErrSecret):
			http.Error(w, "webhook is not configured", http.StatusInternalServerError)
			return
		case errors.Is(err, ErrTimestamp):
			http.Error(w, "invalid webhook timestamp", http.StatusBadRequest)
			return
		default:
			http.Error(w, "unauthorized webhook", http.StatusUnauthorized)
			return
		}
		if !json.Valid(body) {
			http.Error(w, "invalid webhook JSON", http.StatusBadRequest)
			return
		}
		if handle == nil || handle(r.Context(), Delivery{
			Body: body, DeliveryID: r.Header.Get("X-Webhook-Delivery"),
		}) != nil {
			http.Error(w, "webhook processing failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{\"received\":true}\n")
	})
}
