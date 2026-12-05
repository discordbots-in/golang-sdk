package bot

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

const (
	DefaultHeartbeatInterval = time.Minute
	// MinHeartbeatInterval matches the 3/min per-key heartbeat rate limit.
	MinHeartbeatInterval = 20 * time.Second
)

type HeartbeatConfig struct {
	// Interval defaults to DefaultHeartbeatInterval (1m) when <= 0 and is
	// clamped to at least MinHeartbeatInterval (20s).
	Interval    time.Duration
	SkipInitial bool
	OnHeartbeat func(HeartbeatResult)
	OnError     func(error)
}

type Heartbeater struct {
	client *Client
	config HeartbeatConfig
	now    func() time.Time

	mu           sync.Mutex
	retryUntil   time.Time
	rateLimitErr *api.APIError
}

func (c *Client) NewHeartbeater(config HeartbeatConfig) *Heartbeater {
	if config.Interval <= 0 {
		config.Interval = DefaultHeartbeatInterval
	} else if config.Interval < MinHeartbeatInterval {
		config.Interval = MinHeartbeatInterval
	}
	return &Heartbeater{
		client: c,
		config: config,
		now:    time.Now,
	}
}

func (h *Heartbeater) Beat(ctx context.Context) (HeartbeatResult, error) {
	if h.client == nil {
		return HeartbeatResult{}, errors.New("discordbots: bot client is required")
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	now := h.now()
	if !h.retryUntil.IsZero() && now.Before(h.retryUntil) {
		return HeartbeatResult{}, h.rateLimitErr
	}

	res, err := h.client.Heartbeat(ctx)
	if err != nil {
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
			if d, ok := apiErr.RetryAfterDurationAt(now); ok && d > 0 {
				h.retryUntil = now.Add(d)
				h.rateLimitErr = apiErr
			}
		}
		return HeartbeatResult{}, err
	}

	h.retryUntil = time.Time{}
	h.rateLimitErr = nil
	return res, nil
}

func (h *Heartbeater) Run(ctx context.Context) {
	if h.config.SkipInitial {
		if !sleepCtx(ctx, h.config.Interval) {
			return
		}
	}
	for {
		wait := h.step(ctx)
		if !sleepCtx(ctx, wait) {
			return
		}
	}
}

func (h *Heartbeater) step(ctx context.Context) time.Duration {
	res, err := h.Beat(ctx)
	if err != nil {
		if h.config.OnError != nil {
			h.config.OnError(err)
		}
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
			if d, ok := apiErr.RetryAfterDurationAt(h.now()); ok && d > h.config.Interval {
				return d
			}
		}
		return h.config.Interval
	}
	if h.config.OnHeartbeat != nil {
		h.config.OnHeartbeat(res)
	}
	return h.config.Interval
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
