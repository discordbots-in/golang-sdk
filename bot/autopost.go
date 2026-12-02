package bot

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

const DefaultAutoPostInterval = 5 * time.Minute

type AutoPostConfig struct {
	// Interval defaults to DefaultAutoPostInterval when <= 0.
	Interval  time.Duration
	Collect   func() Stats
	OnSuccess func(StatsResult)
	OnError   func(error)
}

// AutoPoster keeps the last successfully posted Stats in memory and only calls
// UpdateStats when ServerCount or ShardCount changes.
type AutoPoster struct {
	client *Client
	config AutoPostConfig
	now    func() time.Time

	mu           sync.Mutex
	hasLast      bool
	last         Stats
	retryUntil   time.Time
	rateLimitErr *api.APIError
}

func (c *Client) NewAutoPoster(config AutoPostConfig) *AutoPoster {
	if config.Interval <= 0 {
		config.Interval = DefaultAutoPostInterval
	}
	return &AutoPoster{
		client: c,
		config: config,
		now:    time.Now,
	}
}

func (p *AutoPoster) LastPosted() (Stats, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hasLast {
		return Stats{}, false
	}
	return cloneStats(p.last), true
}

func (p *AutoPoster) PostIfChanged(ctx context.Context, stats Stats) (bool, StatsResult, error) {
	if p.client == nil {
		return false, StatsResult{}, errors.New("discordbots: bot client is required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.hasLast && sameStats(p.last, stats) {
		return false, StatsResult{}, nil
	}
	now := p.now()
	if !p.retryUntil.IsZero() && now.Before(p.retryUntil) {
		return false, StatsResult{}, p.rateLimitErr
	}

	res, err := p.client.UpdateStats(ctx, stats)
	if err != nil {
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
			if d, ok := apiErr.RetryAfterDurationAt(now); ok && d > 0 {
				p.retryUntil = now.Add(d)
				p.rateLimitErr = apiErr
			}
		}
		return false, StatsResult{}, err
	}

	p.last = cloneStats(stats)
	p.hasLast = true
	p.retryUntil = time.Time{}
	p.rateLimitErr = nil
	return true, res, nil
}

func (p *AutoPoster) Run(ctx context.Context) {
	if p.config.Collect == nil {
		return
	}
	for {
		wait := p.step(ctx)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (p *AutoPoster) step(ctx context.Context) time.Duration {
	posted, res, err := p.PostIfChanged(ctx, p.config.Collect())
	if err != nil {
		if p.config.OnError != nil {
			p.config.OnError(err)
		}
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
			if d, ok := apiErr.RetryAfterDurationAt(p.now()); ok && d > p.config.Interval {
				return d
			}
		}
		return p.config.Interval
	}
	if posted && p.config.OnSuccess != nil {
		p.config.OnSuccess(res)
	}
	return p.config.Interval
}

func sameStats(a, b Stats) bool {
	if a.ServerCount != b.ServerCount {
		return false
	}
	if (a.ShardCount == nil) != (b.ShardCount == nil) {
		return false
	}
	return a.ShardCount == nil || *a.ShardCount == *b.ShardCount
}

func cloneStats(s Stats) Stats {
	if s.ShardCount != nil {
		v := *s.ShardCount
		s.ShardCount = &v
	}
	return s
}
