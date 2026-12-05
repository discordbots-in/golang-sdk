package bot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

func TestHeartbeaterBeat(t *testing.T) {
	var (
		mu       sync.Mutex
		nextCode = http.StatusOK
		retryHdr = ""
		hits     atomic.Int32
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		mu.Lock()
		code := nextCode
		retry := retryHdr
		mu.Unlock()

		if code != http.StatusOK {
			if retry != "" {
				w.Header().Set("Retry-After", retry)
			}
			w.WriteHeader(code)
			io.WriteString(w, `{"success":false,"error":"RATE_LIMITED","message":"Slow down"}`)
			return
		}
		io.WriteString(w, `{"discordbotId":"123","status":"online"}`)
	}))
	defer srv.Close()

	c, err := New(api.Config{
		APIKey:         "bot_sec_test",
		MonitorBaseURL: srv.URL,
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	hb := c.NewHeartbeater(HeartbeatConfig{Interval: 5 * time.Second})
	if hb.config.Interval != MinHeartbeatInterval {
		t.Fatalf("clamped interval = %v, want %v", hb.config.Interval, MinHeartbeatInterval)
	}
	hb.now = func() time.Time { return now }

	res, err := hb.Beat(context.Background())
	if err != nil || res.DiscordBotID != "123" || res.Status != "online" {
		t.Fatalf("Beat = (%+v, %v)", res, err)
	}

	mu.Lock()
	nextCode = http.StatusTooManyRequests
	retryHdr = "30"
	mu.Unlock()

	_, err = hb.Beat(context.Background())
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || !apiErr.IsRateLimited() {
		t.Fatalf("expected 429 APIError, got %v", err)
	}

	mu.Lock()
	nextCode = http.StatusOK
	retryHdr = ""
	mu.Unlock()

	now = now.Add(10 * time.Second)
	_, err = hb.Beat(context.Background())
	if !errors.As(err, &apiErr) || !apiErr.IsRateLimited() {
		t.Fatalf("expected cooldown 429 before Retry-After elapses, got %v", err)
	}

	now = now.Add(25 * time.Second)
	res, err = hb.Beat(context.Background())
	if err != nil || res.Status != "online" {
		t.Fatalf("Beat after cooldown = (%+v, %v)", res, err)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("HTTP hits = %d, want 3", got)
	}
}

func TestHeartbeaterRunAndEdgeCases(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		io.WriteString(w, `{"discordbotId":"123","status":"online"}`)
	}))
	defer srv.Close()

	c, err := New(api.Config{
		APIKey:         "bot_sec_test",
		MonitorBaseURL: srv.URL,
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu      sync.Mutex
		results []string
	)
	hb := c.NewHeartbeater(HeartbeatConfig{
		OnHeartbeat: func(res HeartbeatResult) {
			mu.Lock()
			results = append(results, res.Status)
			mu.Unlock()
			cancel()
		},
	})
	if hb.config.Interval != DefaultHeartbeatInterval {
		t.Fatalf("default interval = %v, want %v", hb.config.Interval, DefaultHeartbeatInterval)
	}
	hb.Run(ctx)

	mu.Lock()
	gotLen := len(results)
	mu.Unlock()
	if gotLen != 1 || results[0] != "online" || hits.Load() != 1 {
		t.Fatalf("unexpected Run results=%v hits=%d", results, hits.Load())
	}

	// SkipInitial with already-cancelled context should not send any request.
	before := hits.Load()
	cancelledCtx, cancel2 := context.WithCancel(context.Background())
	cancel2()
	c.NewHeartbeater(HeartbeatConfig{SkipInitial: true}).Run(cancelledCtx)
	if hits.Load() != before {
		t.Fatalf("SkipInitial sent heartbeat on cancelled context")
	}

	var nilBot *Client
	if _, err := nilBot.NewHeartbeater(HeartbeatConfig{}).Beat(context.Background()); err == nil {
		t.Fatal("expected error with nil Client")
	}
}
