# DiscordBots.in Go SDK

A Go client for the [DiscordBots.in API](https://discordbots.in/docs). Read bot and server listings, check votes, publish stats and commands, and verify vote webhooks using only the Go standard library (Go 1.22+).

## Installation

```sh
go get github.com/discordbots-in/golang-sdk
```

| Import | Use |
| --- | --- |
| `github.com/discordbots-in/golang-sdk` | Top-level entry point re-exporting all clients and models |
| `github.com/discordbots-in/golang-sdk/bot` | Bot listing client and `AutoPoster` |
| `github.com/discordbots-in/golang-sdk/server` | Server listing client |
| `github.com/discordbots-in/golang-sdk/api` | Shared `Config`, `APIError`, and response models |
| `github.com/discordbots-in/golang-sdk/webhook` | HTTP handler, signature verification, and event types |

## Listings and votes

Create a listing key under **Manage → Webhooks & API**. Initialize a client at startup and reuse it across requests; both `BotClient` and `ServerClient` are safe for concurrent use. Every method accepts a `context.Context`.

```go
bot, err := discordbots.NewBotClient(discordbots.Config{
	APIKey: os.Getenv("DISCORDBOTS_BOT_API_KEY"),
})
if err != nil {
	return err
}

vote, err := bot.CheckVote(ctx, discordID)
if err != nil {
	return err
}
log.Printf("user %s has an active vote: %t", discordID, vote.HasVoted)
```

| Method | Bot client | Server client |
| --- | --- | --- |
| `Profile(ctx)` | Listing, vote totals, and commands | Listing and vote totals |
| `CheckVote(ctx, discordID)` | Vote on this bot | Vote on this server |
| `UpdateStats(ctx, stats)` | Guild count and optional shard count | Member count and optional online count |
| `SyncCommands(ctx, commands)` | Sync the commands displayed on the listing | — |
| `Heartbeat(ctx)` | Report online uptime to the bot monitor | — |

Use `NewServerClient` with a server listing key. Discord IDs are strings. For a bot's shard count or a server's online count, pass a pointer to send an explicit `0` or leave it `nil` to omit the field.

### Auto-post stats on change

`NewAutoPoster` tracks the last successfully posted `ServerCount` and `ShardCount` in memory and **only calls `UpdateStats` when either value changes**. Failed requests do not update the stored snapshot, and `429` responses automatically back off for `Retry-After`.

```go
poster := bot.NewAutoPoster(discordbots.AutoPostConfig{
	Interval: 5 * time.Minute,
	Collect: func() discordbots.BotStats {
		shards := session.ShardCount
		return discordbots.BotStats{
			ServerCount: len(session.State.Guilds),
			ShardCount:  &shards,
		}
	},
	OnError: func(err error) {
		log.Printf("autopost stats: %v", err)
	},
})
go poster.Run(ctx)
```

For event-driven updates (such as Discord guild join/leave handlers), call `poster.PostIfChanged(ctx, stats)` directly — it shares the same in-memory state and `429` cooldown safely across goroutines.

### Bot heartbeat (uptime)

Send periodic uptime heartbeats to `https://bot-monitor.discordbots.in/api/v1/heartbeat` using the same Bot API key (expected every 1 minute; missing 2 consecutive heartbeats marks the bot offline; rate limit is 3 req/min per key):

```go
hb, err := bot.Heartbeat(ctx)
if err != nil {
	return err
}
log.Printf("heartbeat: %s (%s)", hb.DiscordBotID, hb.Status)

// Or run automatically every 1 minute (clamped to >= 20s)
go bot.NewHeartbeater(discordbots.HeartbeatConfig{
	OnHeartbeat: func(res discordbots.HeartbeatResult) {
		log.Printf("heartbeat OK: %s", res.Status)
	},
	OnError: func(err error) {
		log.Printf("heartbeat failed: %v", err)
	},
}).Run(ctx)
```

### Client configuration

| Field | Default / behavior |
| --- | --- |
| `APIKey` | Required listing API key |
| `ResourceID` | Optional listing, client, or guild ID (defaults to the listing bound to the key) |
| `UseAPIKeyHeader` | Send `X-API-Key` instead of `Authorization: Bearer` |
| `BaseURL` | `https://api.discordbots.in` (must be HTTPS with no credentials, query, or fragment) |
| `MonitorBaseURL` | `https://bot-monitor.discordbots.in` (must be HTTPS with no credentials, query, or fragment) |
| `HTTPClient` | `http.Client` with a 15s timeout (copied with redirects disabled to protect credentials) |

### Run a vote command

Both examples respond to `!voted` by checking the sender's vote on your listing. Pick the library your bot uses:

| Example | Go version | Run from the repository root |
| --- | --- | --- |
| [DiscordGo](examples/discordgo/main.go) | 1.22+ | `go -C examples/discordgo run .` |
| [DisGo](examples/disgo/main.go) | 1.24+ | `go -C examples/disgo run .` |

Set `DISCORD_TOKEN` to your Discord bot token and `DISCORDBOTS_BOT_API_KEY` to its DiscordBots.in listing key. Enable **Message Content Intent** in the Discord Developer Portal, invite the bot to a server with **View Channel** and **Send Messages** permissions, start an example, and send `!voted` in a channel.

## Vote webhooks

Mount a `POST` handler at the URL registered in the listing dashboard. `Verifier.Handler` verifies the raw request body before invoking your callback, or you can call `Verifier.Verify(headers, rawBody)` directly.

```go
verifier := webhook.Verifier{
	Secret:           os.Getenv("DISCORDBOTS_WEBHOOK_SECRET"),
	RequireSignature: true,
	RequireTimestamp: true,
}
mux.Handle("/votes", verifier.Handler(func(ctx context.Context, delivery webhook.Delivery) error {
	event, err := delivery.ParseEvent()
	if err != nil {
		return err
	}
	if event.Event == "VOTE" && event.Vote != nil && event.User != nil {
		log.Printf("delivery %s: vote %s from %s (weight %d)",
			delivery.DeliveryID, event.Vote.ID, event.User.DiscordID, event.Vote.Weight)
	}
	return nil
}))
```

- Setting `RequireSignature: true` disables the plain-secret `Authorization` header fallback and requires `X-Webhook-Signature-256`.
- Setting `RequireTimestamp: true` rejects requests missing `X-Webhook-Timestamp` or older/newer than five minutes.
- A `nil` error acknowledges delivery with HTTP `200`; returning an error responds with HTTP `500`. Record `event.Vote.ID` alongside the reward grant in the same transaction so retried deliveries stay idempotent.

## Rate limits and API errors

The DiscordBots.in API enforces **60 requests/minute** per API key by default and **30 requests/minute** for stats updates and command syncs. Direct client methods (`Profile`, `CheckVote`, `UpdateStats`, `SyncCommands`) fail fast without automatic retries; `AutoPoster` skips unchanged stats and honors `Retry-After` on `429` responses.

Use `errors.As` to inspect the HTTP status, service error code, and rate-limit headers (`RetryAfter`, `RateLimit`, `RateLimitRemaining`, `RateLimitReset`). `IsRateLimited()` and `RetryAfterDuration()` help handle `429` responses cleanly:

```go
var apiErr *discordbots.APIError
if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
	if wait, ok := apiErr.RetryAfterDuration(); ok {
		log.Printf("rate limited; retry in %s", wait)
	}
}
```
