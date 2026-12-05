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

	"github.com/discordbots-in/golang-sdk"
	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
)

func main() {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("set DISCORD_TOKEN to your Discord bot token")
	}
	listing, err := discordbots.NewBotClient(discordbots.Config{
		APIKey: os.Getenv("DISCORDBOTS_BOT_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		client    *bot.Client
		startOnce sync.Once
	)
	poster := listing.NewAutoPoster(discordbots.AutoPostConfig{
		Interval: 5 * time.Minute,
		Collect: func() discordbots.BotStats {
			shards := 1
			return discordbots.BotStats{
				ServerCount: client.Caches.GuildsLen(),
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

	heartbeater := listing.NewHeartbeater(discordbots.HeartbeatConfig{
		OnError: func(err error) {
			log.Printf("heartbeat: %v", err)
		},
	})

	client, err = disgo.New(token,
		bot.WithGatewayConfigOpts(gateway.WithIntents(gateway.IntentGuilds, gateway.IntentGuildMessages, gateway.IntentMessageContent)),
		bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagGuilds)),
		bot.WithEventListenerFunc(func(*events.Ready) {
			startOnce.Do(func() {
				go poster.Run(ctx)
				go heartbeater.Run(ctx)
			})
		}),
		bot.WithEventListenerFunc(func(event *events.MessageCreate) {
			if event.Message.Author.Bot || event.Message.Content != "!voted" {
				return
			}
			lookup, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			vote, err := listing.CheckVote(lookup, event.Message.Author.ID.String())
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
			_, err = event.Client().Rest.CreateMessage(event.ChannelID, discord.NewMessageCreate().WithContent(reply))
			if err != nil {
				log.Printf("reply to !voted: %v", err)
			}
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := client.OpenGateway(ctx); err != nil {
		log.Fatal(err)
	}
	defer client.Close(context.Background())
	<-ctx.Done()
}
