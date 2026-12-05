package api_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

func TestAPIError(t *testing.T) {
	for _, tc := range []struct {
		status                       int
		body, code, message, details string
	}{
		{401, `{"success":false,"error":"UNAUTHORIZED","message":"Missing API key"}`, "UNAUTHORIZED", "Missing API key", ""},
		{400, `{"success":false,"error":"BAD_REQUEST","message":"Invalid count","details":{"count":"Required"}}`, "BAD_REQUEST", "Invalid count", `{"count":"Required"}`},
		{429, `{"success":false,"error":{"code":"RATE_LIMITED","message":"Slow down","details":null}}`, "RATE_LIMITED", "Slow down", "null"},
		{502, "<html>upstream error</html>", "", "Bad Gateway", ""},
		{200, `{"success":false,"error":"FAILED","message":"Request failed"}`, "FAILED", "Request failed", ""},
		{200, `{"success":false}`, "", "request failed", ""},
		{400, `{"success":false,"error":{"code":"BAD_REQUEST","details":null},"details":{"field":"invalid"}}`, "BAD_REQUEST", "Bad Request", `{"field":"invalid"}`},
	} {
		t.Run(tc.message, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "60")
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/bots")
			if err != nil {
				t.Fatal(err)
			}
			_, err = api.Request[struct{}](context.Background(), c, http.MethodGet, "", nil)
			var apiErr *api.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("expected api.APIError, got %v", err)
			}
			if apiErr.StatusCode != tc.status || apiErr.Code != tc.code || apiErr.Message != tc.message ||
				string(apiErr.Details) != tc.details ||
				apiErr.RetryAfter != "60" || apiErr.RateLimitRemaining != "0" {
				t.Fatalf("unexpected API error: %+v", *apiErr)
			}
			if tc.code == "" && !strings.Contains(apiErr.Error(), tc.message) {
				t.Fatalf("unexpected Error() string without code: %q", apiErr.Error())
			}
			if tc.code != "" && (!strings.Contains(apiErr.Error(), tc.code) || !strings.Contains(apiErr.Error(), tc.message)) {
				t.Fatalf("unexpected Error() string with code: %q", apiErr.Error())
			}
		})
	}
}

func TestAPIErrorRateLimitHelpers(t *testing.T) {
	var nilErr *api.APIError
	if nilErr.IsRateLimited() {
		t.Fatal("nil APIError should not be rate limited")
	}
	if _, ok := nilErr.RetryAfterDuration(); ok {
		t.Fatal("nil APIError should not return RetryAfterDuration")
	}

	err429 := &api.APIError{StatusCode: http.StatusTooManyRequests, RetryAfter: "60"}
	if !err429.IsRateLimited() {
		t.Fatal("expected IsRateLimited() == true for 429")
	}
	d, ok := err429.RetryAfterDuration()
	if !ok || d != 60*time.Second {
		t.Fatalf("RetryAfterDuration() = %v, %t, want 60s, true", d, ok)
	}

	err500 := &api.APIError{StatusCode: http.StatusInternalServerError, RetryAfter: "invalid"}
	if err500.IsRateLimited() {
		t.Fatal("500 should not be rate limited")
	}
	if _, ok := err500.RetryAfterDuration(); ok {
		t.Fatal("expected ok=false for invalid RetryAfter")
	}

	errNeg := &api.APIError{StatusCode: http.StatusTooManyRequests, RetryAfter: "-5"}
	if _, ok := errNeg.RetryAfterDuration(); ok {
		t.Fatal("expected ok=false for negative RetryAfter")
	}

	future := time.Now().Add(45 * time.Second).UTC().Format(http.TimeFormat)
	errDate := &api.APIError{StatusCode: http.StatusTooManyRequests, RetryAfter: future}
	d, ok = errDate.RetryAfterDuration()
	if !ok || d <= 0 || d > 46*time.Second {
		t.Fatalf("HTTP date RetryAfterDuration() = %v, %t", d, ok)
	}
}

func TestClientValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  api.Config
	}{
		{"empty key", api.Config{}},
		{"whitespace key", api.Config{APIKey: "   "}},
		{"space in key", api.Config{APIKey: "bot key"}},
		{"control char in key", api.Config{APIKey: "bot\x00key"}},
		{"http base url", api.Config{APIKey: "bot_key", BaseURL: "http://api.discordbots.in"}},
		{"userinfo in base url", api.Config{APIKey: "bot_key", BaseURL: "https://user@api.discordbots.in"}},
		{"query in base url", api.Config{APIKey: "bot_key", BaseURL: "https://api.discordbots.in?a=1"}},
		{"fragment in base url", api.Config{APIKey: "bot_key", BaseURL: "https://api.discordbots.in#frag"}},
		{"invalid resource id", api.Config{APIKey: "bot_key", ResourceID: "../other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := api.New(tc.cfg, "/api/v1/bots"); err == nil {
				t.Fatal("expected error for invalid config")
			}
		})
	}

	for _, badID := range []string{"", ".", "..", "a/b", `a\b`, " 123 "} {
		t.Run("badID/"+badID, func(t *testing.T) {
			if _, err := api.IDSegment(badID); err == nil {
				t.Fatalf("expected error for bad ID %q", badID)
			}
		})
	}
}

func TestTransportEdgeCases(t *testing.T) {
	t.Run("redirects disabled", func(t *testing.T) {
		targetHits := 0
		target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			targetHits++
			io.WriteString(w, `{"success":true,"data":{}}`)
		}))
		defer target.Close()

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		}))
		defer srv.Close()

		c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/bots")
		if err != nil {
			t.Fatal(err)
		}
		_, err = api.Request[struct{}](context.Background(), c, http.MethodGet, "", nil)
		var apiErr *api.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusFound {
			t.Fatalf("expected 302 APIError, got %v", err)
		}
		if targetHits != 0 {
			t.Fatalf("expected redirect not to be followed, got %d hits", targetHits)
		}
	})

	for _, tc := range []struct {
		name string
		body string
	}{
		{"invalid json", `{not-json`},
		{"missing data", `{"success":true}`},
		{"null data", `{"success":true,"data":null}`},
		{"oversized response", strings.Repeat("x", (8<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/bots")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := api.Request[struct{}](context.Background(), c, http.MethodGet, "", nil); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestRequestDirect(t *testing.T) {
	type payload struct {
		Status string `json:"status"`
	}

	t.Run("direct json", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"status":"online"}`)
		}))
		defer srv.Close()

		c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/heartbeat")
		if err != nil {
			t.Fatal(err)
		}
		got, err := api.RequestDirect[payload](context.Background(), c, http.MethodPost, "", nil)
		if err != nil || got.Status != "online" {
			t.Fatalf("RequestDirect = (%+v, %v), want online", got, err)
		}
	})

	t.Run("enveloped success", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"success":true,"data":{"status":"online"}}`)
		}))
		defer srv.Close()

		c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/heartbeat")
		if err != nil {
			t.Fatal(err)
		}
		got, err := api.RequestDirect[payload](context.Background(), c, http.MethodPost, "", nil)
		if err != nil || got.Status != "online" {
			t.Fatalf("RequestDirect = (%+v, %v), want online", got, err)
		}
	})

	t.Run("enveloped failure", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"success":false,"error":"UNAUTHORIZED","message":"Bad key"}`)
		}))
		defer srv.Close()

		c, err := api.New(api.Config{APIKey: "bot_sec_test", BaseURL: srv.URL, HTTPClient: srv.Client()}, "/api/v1/heartbeat")
		if err != nil {
			t.Fatal(err)
		}
		_, err = api.RequestDirect[payload](context.Background(), c, http.MethodPost, "", nil)
		var apiErr *api.APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "UNAUTHORIZED" {
			t.Fatalf("expected UNAUTHORIZED APIError, got %v", err)
		}
	})
}
