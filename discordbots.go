// Package discordbots provides clients for the DiscordBots.in developer API
// and vote webhooks.
package discordbots

import (
	"github.com/discordbots-in/golang-sdk/api"
	"github.com/discordbots-in/golang-sdk/bot"
	"github.com/discordbots-in/golang-sdk/server"
	"github.com/discordbots-in/golang-sdk/webhook"
)

const (
	DefaultBaseURL           = api.DefaultBaseURL
	DefaultMonitorBaseURL    = api.DefaultMonitorBaseURL
	DefaultAutoPostInterval  = bot.DefaultAutoPostInterval
	DefaultHeartbeatInterval = bot.DefaultHeartbeatInterval
	MinHeartbeatInterval     = bot.MinHeartbeatInterval
)

type (
	Config     = api.Config
	APIError   = api.APIError
	Owner      = api.Owner
	Category   = api.Category
	VoteTotals = api.VoteTotals
	VoteStatus = api.VoteStatus

	BotClient         = bot.Client
	BotProfile        = bot.Profile
	Bot               = bot.Bot
	Command           = bot.Command
	CommandSyncResult = bot.CommandSyncResult
	BotStats          = bot.Stats
	BotStatsResult    = bot.StatsResult
	AutoPostConfig    = bot.AutoPostConfig
	AutoPoster        = bot.AutoPoster
	HeartbeatResult   = bot.HeartbeatResult
	HeartbeatConfig   = bot.HeartbeatConfig
	Heartbeater       = bot.Heartbeater

	ServerClient      = server.Client
	ServerProfile     = server.Profile
	Server            = server.Server
	ServerStats       = server.Stats
	ServerStatsResult = server.StatsResult

	WebhookVerifier   = webhook.Verifier
	WebhookDelivery   = webhook.Delivery
	WebhookEvent      = webhook.Event
	WebhookVote       = webhook.Vote
	WebhookVoter      = webhook.Voter
	WebhookListing    = webhook.Listing
	WebhookTestTarget = webhook.TestTarget
)

var (
	ErrWebhookSecret         = webhook.ErrSecret
	ErrWebhookTimestamp      = webhook.ErrTimestamp
	ErrWebhookAuthentication = webhook.ErrAuthentication
)

func NewBotClient(config Config) (*BotClient, error) {
	return bot.New(config)
}

func NewServerClient(config Config) (*ServerClient, error) {
	return server.New(config)
}
