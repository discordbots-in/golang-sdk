// Package bot provides the DiscordBots.in bot listing client and stats auto-poster.
package bot

import (
	"context"
	"net/http"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

type Client struct {
	client  *api.Client
	monitor *api.Client
}

func New(config api.Config) (*Client, error) {
	c, err := api.New(config, "/api/v1/bots")
	if err != nil {
		return nil, err
	}
	monitorCfg := config
	monitorCfg.ResourceID = ""
	monitorCfg.BaseURL = config.MonitorBaseURL
	if monitorCfg.BaseURL == "" {
		monitorCfg.BaseURL = api.DefaultMonitorBaseURL
	}
	m, err := api.New(monitorCfg, "/api/v1/heartbeat")
	if err != nil {
		return nil, err
	}
	return &Client{client: c, monitor: m}, nil
}

func (c *Client) Heartbeat(ctx context.Context) (HeartbeatResult, error) {
	return api.RequestDirect[HeartbeatResult](ctx, c.monitor, http.MethodPost, "", nil)
}

func (c *Client) Profile(ctx context.Context) (Profile, error) {
	return api.Request[Profile](ctx, c.client, http.MethodGet, "", nil)
}

func (c *Client) SyncCommands(ctx context.Context, commands []Command) (CommandSyncResult, error) {
	if commands == nil {
		commands = []Command{}
	}
	return api.Request[CommandSyncResult](ctx, c.client, http.MethodPut, "/commands", commands)
}

func (c *Client) CheckVote(ctx context.Context, discordID string) (api.VoteStatus, error) {
	id, err := api.IDSegment(discordID)
	if err != nil {
		return api.VoteStatus{}, err
	}
	return api.Request[api.VoteStatus](ctx, c.client, http.MethodGet, "/votes/"+id, nil)
}

func (c *Client) UpdateStats(ctx context.Context, stats Stats) (StatsResult, error) {
	return api.Request[StatsResult](ctx, c.client, http.MethodPost, "/stats", stats)
}

type Profile struct {
	Bot      Bot            `json:"bot"`
	Votes    api.VoteTotals `json:"votes"`
	Commands []Command      `json:"commands"`
}

type Bot struct {
	ID           string         `json:"id"`
	ClientID     string         `json:"clientId"`
	Name         string         `json:"name"`
	Avatar       *string        `json:"avatar"`
	AvatarURL    *string        `json:"avatarUrl"`
	Banner       *string        `json:"banner"`
	BannerURL    *string        `json:"bannerUrl"`
	Prefix       *string        `json:"prefix"`
	ShortDesc    *string        `json:"shortDesc"`
	LongDesc     *string        `json:"longDesc"`
	InviteURL    *string        `json:"inviteUrl"`
	SupportURL   *string        `json:"supportUrl"`
	WebsiteURL   *string        `json:"websiteUrl"`
	GitHubURL    *string        `json:"githubUrl"`
	DonateURL    *string        `json:"donateUrl"`
	Vanity       *string        `json:"vanity"`
	ServerCount  int            `json:"serverCount"`
	ShardCount   int            `json:"shardCount"`
	IsApproved   bool           `json:"isApproved"`
	IsCertified  bool           `json:"isCertified"`
	IsFeatured   bool           `json:"isFeatured"`
	Status       string         `json:"status"`
	VotesCount   int            `json:"votesCount"`
	WeeklyVotes  int            `json:"weeklyVotes"`
	MonthlyVotes int            `json:"monthlyVotes"`
	Owner        api.Owner      `json:"owner"`
	Categories   []api.Category `json:"categories"`
	CreatedAt    *time.Time     `json:"createdAt"`
	UpdatedAt    *time.Time     `json:"updatedAt"`
}

type Command struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category,omitempty"`
	Usage       string `json:"usage,omitempty"`
}

type CommandSyncResult struct {
	BotID     string     `json:"botId"`
	ClientID  string     `json:"clientId"`
	Count     int        `json:"count"`
	UpdatedAt *time.Time `json:"updatedAt"`
	Commands  []Command  `json:"commands"`
}

// ShardCount is a pointer so callers can distinguish omitting it (nil) from 0.
type Stats struct {
	ServerCount int  `json:"serverCount"`
	ShardCount  *int `json:"shardCount,omitempty"`
}

type StatsResult struct {
	BotID       string    `json:"botId"`
	ClientID    string    `json:"clientId"`
	Name        string    `json:"name"`
	ServerCount int       `json:"serverCount"`
	ShardCount  int       `json:"shardCount"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type HeartbeatResult struct {
	DiscordBotID string `json:"discordbotId"`
	Status       string `json:"status"`
}
