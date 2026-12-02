// Package server provides the DiscordBots.in server listing client.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/discordbots-in/golang-sdk/api"
)

type Client struct{ client *api.Client }

func New(config api.Config) (*Client, error) {
	c, err := api.New(config, "/api/v1/servers")
	if err != nil {
		return nil, err
	}
	return &Client{client: c}, nil
}

func (c *Client) Profile(ctx context.Context) (Profile, error) {
	return api.Request[Profile](ctx, c.client, http.MethodGet, "", nil)
}

func (c *Client) UpdateStats(ctx context.Context, stats Stats) (StatsResult, error) {
	return api.Request[StatsResult](ctx, c.client, http.MethodPost, "/stats", stats)
}

func (c *Client) CheckVote(ctx context.Context, discordID string) (api.VoteStatus, error) {
	id, err := api.IDSegment(discordID)
	if err != nil {
		return api.VoteStatus{}, err
	}
	return api.Request[api.VoteStatus](ctx, c.client, http.MethodGet, "/votes/"+id, nil)
}

type Profile struct {
	Server Server         `json:"server"`
	Votes  api.VoteTotals `json:"votes"`
}

type Server struct {
	ID          string         `json:"id"`
	GuildID     string         `json:"guildId"`
	Name        string         `json:"name"`
	Icon        *string        `json:"icon"`
	IconURL     *string        `json:"iconUrl"`
	Banner      *string        `json:"banner"`
	BannerURL   *string        `json:"bannerUrl"`
	ShortDesc   *string        `json:"shortDesc"`
	LongDesc    *string        `json:"longDesc"`
	InviteURL   *string        `json:"inviteUrl"`
	Vanity      *string        `json:"vanity"`
	MemberCount int            `json:"memberCount"`
	OnlineCount int            `json:"onlineCount"`
	IsApproved  bool           `json:"isApproved"`
	IsPartner   bool           `json:"isPartner"`
	IsFeatured  bool           `json:"isFeatured"`
	Owner       api.Owner      `json:"owner"`
	Categories  []api.Category `json:"categories"`
}

// OnlineCount is a pointer so callers can distinguish omitting it (nil) from 0.
type Stats struct {
	MemberCount int  `json:"memberCount"`
	OnlineCount *int `json:"onlineCount,omitempty"`
}

type StatsResult struct {
	ServerID    string    `json:"serverId"`
	GuildID     string    `json:"guildId"`
	Name        string    `json:"name"`
	MemberCount int       `json:"memberCount"`
	OnlineCount int       `json:"onlineCount"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
