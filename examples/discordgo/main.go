package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/discordbots-in/golang-sdk"
)

func registerHandlers(ctx context.Context, session *discordgo.Session, bot *discordbots.BotClient) {
	poster := bot.NewAutoPoster(discordbots.AutoPostConfig{
		Interval: 5 * time.Minute,
		Collect: func() discordbots.BotStats {
			session.State.RLock()
			guilds := len(session.State.Guilds)
			session.State.RUnlock()
			shards := session.ShardCount
			if shards == 0 {
				shards = 1
			}
			return discordbots.BotStats{
				ServerCount: guilds,
				ShardCount:  &shards,
			}
		},
		OnSuccess: func(res discordbots.BotStatsResult) {
			log.Printf("posted stats: %d guilds, %d shards", res.ServerCount, res.ShardCount)
		},
		OnError: func(err error) {
			log.Printf("autopost stats: %v", err)
		},
	})

	heartbeater := bot.NewHeartbeater(discordbots.HeartbeatConfig{
		OnError: func(err error) {
			log.Printf("heartbeat: %v", err)
		},
	})

	var startOnce sync.Once
	session.AddHandler(func(*discordgo.Session, *discordgo.Ready) {
		startOnce.Do(func() {
			go poster.Run(ctx)
			go heartbeater.Run(ctx)
		})
	})

	session.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		if m.Author == nil || m.Author.Bot || m.Content != "!voted" {
			return
		}

		lookup, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		vote, err := bot.CheckVote(lookup, m.Author.ID)
		reply := "You can vote now."
		if err != nil {
			var apiErr *discordbots.APIError
			if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
				log.Printf("check vote rate limited (Retry-After=%s): %v", apiErr.RetryAfter, apiErr)
				reply = "Rate limited right now. Please try again shortly."
			} else {
				log.Printf("check vote: %v", err)
				reply = "Couldn't check your vote right now."
			}
		} else if vote.HasVoted {
			reply = "Your vote is active. Thanks!"
		}
		if _, err := s.ChannelMessageSend(m.ChannelID, reply); err != nil {
			log.Printf("reply to !voted: %v", err)
		}
	})
}

func main() {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("set DISCORD_TOKEN to your Discord bot token")
	}
	bot, err := discordbots.NewBotClient(discordbots.Config{
		APIKey: os.Getenv("DISCORDBOTS_BOT_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatal(err)
	}
	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	registerHandlers(ctx, session, bot)

	if err := session.Open(); err != nil {
		log.Fatal(err)
	}
	defer session.Close()
	<-ctx.Done()
}
