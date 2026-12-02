package bot

import (
	"context"
	"encoding/json"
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

func TestAutoPosterPostIfChanged(t *testing.T) {
	var (
		mu       sync.Mutex
		posted   []Stats
		nextCode = http.StatusOK
		retryHdr = ""
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		var stats Stats
		if err := json.NewDecoder(r.Body).Decode(&stats); err != nil {
			t.Fatalf("decode stats: %v", err)
		}
		mu.Lock()
		posted = append(posted, stats)
		mu.Unlock()
		shards := 0
		if stats.ShardCount != nil {
			shards = *stats.ShardCount
		}
		json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": StatsResult{
				BotID:       "bot_1",
				ServerCount: stats.ServerCount,
				ShardCount:  shards,
				UpdatedAt:   time.Unix(1700000000, 0).UTC(),
			},
		})
	}))
	defer srv.Close()

	c, err := New(api.Config{
		APIKey:     "bot_sec_test",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	poster := c.NewAutoPoster(AutoPostConfig{})
	poster.now = func() time.Time { return now }

	if _, ok := poster.LastPosted(); ok {
		t.Fatal("expected no LastPosted before first post")
	}

	shards := 2
	didPost, res, err := poster.PostIfChanged(context.Background(), Stats{ServerCount: 10, ShardCount: &shards})
	if err != nil || !didPost || res.ServerCount != 10 || res.ShardCount != 2 {
		t.Fatalf("first post = (%t, %+v, %v), want posted=true, 10/2", didPost, res, err)
	}

	// Mutating caller's pointer target must not affect stored state.
	shards = 99
	last, ok := poster.LastPosted()
	if !ok || last.ServerCount != 10 || last.ShardCount == nil || *last.ShardCount != 2 {
		t.Fatalf("LastPosted = (%+v, %t), want 10/2", last, ok)
	}

	sameShards := 2
	didPost, _, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 10, ShardCount: &sameShards})
	if err != nil || didPost {
		t.Fatalf("unchanged post = (%t, %v), want (false, nil)", didPost, err)
	}

	didPost, res, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 11, ShardCount: &sameShards})
	if err != nil || !didPost || res.ServerCount != 11 {
		t.Fatalf("server change = (%t, %+v, %v)", didPost, res, err)
	}

	didPost, _, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 11, ShardCount: nil})
	if err != nil || !didPost {
		t.Fatalf("shard nil change = (%t, %v), want (true, nil)", didPost, err)
	}

	mu.Lock()
	nextCode = http.StatusTooManyRequests
	retryHdr = "30"
	mu.Unlock()

	didPost, _, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 12})
	var apiErr *api.APIError
	if didPost || !errors.As(err, &apiErr) || !apiErr.IsRateLimited() {
		t.Fatalf("expected 429 APIError, got didPost=%t err=%v", didPost, err)
	}
	last, _ = poster.LastPosted()
	if last.ServerCount != 11 || last.ShardCount != nil {
		t.Fatalf("failed post mutated LastPosted: %+v", last)
	}

	mu.Lock()
	nextCode = http.StatusOK
	retryHdr = ""
	mu.Unlock()

	now = now.Add(10 * time.Second)
	didPost, _, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 12})
	if didPost || !errors.As(err, &apiErr) || !apiErr.IsRateLimited() {
		t.Fatalf("expected cached cooldown 429 before Retry-After elapses, got (%t, %v)", didPost, err)
	}

	now = now.Add(25 * time.Second)
	didPost, res, err = poster.PostIfChanged(context.Background(), Stats{ServerCount: 12})
	if err != nil || !didPost || res.ServerCount != 12 {
		t.Fatalf("post after cooldown = (%t, %+v, %v)", didPost, res, err)
	}

	mu.Lock()
	totalPosts := len(posted)
	mu.Unlock()
	if totalPosts != 4 {
		t.Fatalf("total HTTP posts = %d, want 4", totalPosts)
	}
}

func TestAutoPosterRun(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var stats Stats
		_ = json.NewDecoder(r.Body).Decode(&stats)
		json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": StatsResult{
				BotID:       "bot_1",
				ServerCount: stats.ServerCount,
				UpdatedAt:   time.Now().UTC(),
			},
		})
	}))
	defer srv.Close()

	c, err := New(api.Config{
		APIKey:     "bot_sec_test",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu       sync.Mutex
		guilds   = 5
		results  []int
		errCount int
	)

	poster := c.NewAutoPoster(AutoPostConfig{
		Interval: 10 * time.Millisecond,
		Collect: func() Stats {
			mu.Lock()
			defer mu.Unlock()
			return Stats{ServerCount: guilds}
		},
		OnSuccess: func(res StatsResult) {
			mu.Lock()
			results = append(results, res.ServerCount)
			if len(results) == 1 {
				guilds = 6
			} else if len(results) >= 2 {
				cancel()
			}
			mu.Unlock()
		},
		OnError: func(error) {
			mu.Lock()
			errCount++
			mu.Unlock()
		},
	})

	poster.Run(ctx)

	mu.Lock()
	defer mu.Unlock()
	if errCount != 0 || len(results) != 2 || results[0] != 5 || results[1] != 6 {
		t.Fatalf("unexpected Run results=%v errCount=%d", results, errCount)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("HTTP hits = %d, want 2", got)
	}
}

func TestAutoPosterEdgeCases(t *testing.T) {
	var nilBot *Client
	p := nilBot.NewAutoPoster(AutoPostConfig{})
	if p.config.Interval != DefaultAutoPostInterval {
		t.Fatalf("default interval = %v, want %v", p.config.Interval, DefaultAutoPostInterval)
	}
	if _, _, err := p.PostIfChanged(context.Background(), Stats{ServerCount: 1}); err == nil {
		t.Fatal("expected error with nil Client")
	}
	p.Run(context.Background())
}
