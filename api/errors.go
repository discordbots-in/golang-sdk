package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type APIError struct {
	StatusCode         int
	Code               string
	Message            string
	Details            json.RawMessage
	RetryAfter         string
	RateLimit          string
	RateLimitRemaining string
	RateLimitReset     string
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("discordbots: API HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("discordbots: API HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

func (e *APIError) IsRateLimited() bool {
	return e != nil && e.StatusCode == http.StatusTooManyRequests
}

func (e *APIError) RetryAfterDuration() (time.Duration, bool) {
	return e.RetryAfterDurationAt(time.Now())
}

// RetryAfterDurationAt parses RetryAfter relative to now (seconds or HTTP-date).
func (e *APIError) RetryAfterDurationAt(now time.Time) (time.Duration, bool) {
	if e == nil {
		return 0, false
	}
	raw := strings.TrimSpace(e.RetryAfter)
	if raw == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if secs < 0 {
			return 0, false
		}
		return time.Duration(secs) * time.Second, true
	}
	t, err := http.ParseTime(raw)
	if err != nil {
		return 0, false
	}
	d := t.Sub(now)
	if d < 0 {
		d = 0
	}
	return d, true
}

func parseAPIError(resp *http.Response, data []byte) *APIError {
	msg := http.StatusText(resp.StatusCode)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		msg = "request failed"
	}
	e := &APIError{
		StatusCode:         resp.StatusCode,
		Message:            msg,
		RetryAfter:         resp.Header.Get("Retry-After"),
		RateLimit:          resp.Header.Get("X-RateLimit-Limit"),
		RateLimitRemaining: resp.Header.Get("X-RateLimit-Remaining"),
		RateLimitReset:     resp.Header.Get("X-RateLimit-Reset"),
	}
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Details json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return e
	}
	if envelope.Message != "" {
		e.Message = envelope.Message
	}
	e.Details = envelope.Details
	var detail struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Details json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(envelope.Error, &detail); err == nil {
		e.Code = detail.Code
		if detail.Details != nil && (len(e.Details) == 0 || !bytes.Equal(bytes.TrimSpace(detail.Details), []byte("null"))) {
			e.Details = detail.Details
		}
		if detail.Message != "" {
			e.Message = detail.Message
		}
	} else {
		_ = json.Unmarshal(envelope.Error, &e.Code)
	}
	return e
}
