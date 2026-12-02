package api

import "time"

type Owner struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	DiscordID string  `json:"discordId"`
	Avatar    *string `json:"avatar"`
}

type Category struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
	Icon        string     `json:"icon"`
	Type        string     `json:"type"`
	CreatedAt   *time.Time `json:"createdAt"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

type VoteTotals struct {
	Total      int `json:"total"`
	Last7Days  int `json:"last7Days"`
	Last30Days int `json:"last30Days"`
	Weekly     int `json:"weekly"`
	Monthly    int `json:"monthly"`
	Today      int `json:"today"`
}

// VoteStatus carries both v1 vote-check fields (LastVoteAt, ExpiresAt, VoteWeight)
// and legacy alias fields (LastVotedAt, NextVoteAt, Multiplier).
type VoteStatus struct {
	HasVoted    bool       `json:"hasVoted"`
	LastVotedAt *time.Time `json:"lastVotedAt"`
	NextVoteAt  *time.Time `json:"nextVoteAt"`
	IsWeekend   bool       `json:"isWeekend"`
	Multiplier  int        `json:"multiplier"`

	DiscordID      string     `json:"discordId"`
	UserID         string     `json:"userId"`
	Username       string     `json:"username"`
	Voted          int        `json:"voted"`
	CanVote        *bool      `json:"canVote"`
	LastVoteAt     *time.Time `json:"lastVoteAt"`
	VoteWeight     *int       `json:"voteWeight"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	RemainingMS    *int64     `json:"remainingMs"`
	UserTotalVotes *int       `json:"userTotalVotes"`
}
