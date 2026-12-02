package webhook

import "time"

// Event is the JSON payload of a vote or dashboard test delivery.
// Vote deliveries include User, Vote, and either Bot or Server.
// Test deliveries include Target and Message.
type Event struct {
	Event     string      `json:"event"`
	Type      string      `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	BotID     string      `json:"botId,omitempty"`
	ServerID  string      `json:"serverId,omitempty"`
	Bot       *Listing    `json:"bot,omitempty"`
	Server    *Listing    `json:"server,omitempty"`
	User      *Voter      `json:"user,omitempty"`
	Vote      *Vote       `json:"vote,omitempty"`
	Target    *TestTarget `json:"target,omitempty"`
	Message   string      `json:"message,omitempty"`
}

type Vote struct {
	ID                string    `json:"id"`
	Weight            int       `json:"weight"`
	CooldownExpiresAt time.Time `json:"cooldownExpiresAt"`
}

type Voter struct {
	ID        string `json:"id"`
	DiscordID string `json:"discordId"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
}

type Listing struct {
	ID           string `json:"id"`
	ClientID     string `json:"clientId,omitempty"`
	GuildID      string `json:"guildId,omitempty"`
	Name         string `json:"name"`
	VotesCount   int    `json:"votesCount"`
	WeeklyVotes  int    `json:"weeklyVotes"`
	MonthlyVotes int    `json:"monthlyVotes"`
}

type TestTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}
