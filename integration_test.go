//go:build integration

package discordbots_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/discordbots-in/golang-sdk"
)

func TestLiveProfile(t *testing.T) {
	botKey := os.Getenv("DISCORDBOTS_BOT_API_KEY")
	serverKey := os.Getenv("DISCORDBOTS_SERVER_API_KEY")
	if botKey == "" && serverKey == "" {
		t.Fatal("set DISCORDBOTS_BOT_API_KEY or DISCORDBOTS_SERVER_API_KEY")
	}
	t.Run("bot", func(t *testing.T) {
		if botKey == "" {
			t.Skip("bot key not configured")
		}
		client, err := discordbots.NewBotClient(discordbots.Config{APIKey: botKey})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		profile, err := client.Profile(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if profile.Bot.ClientID == "" {
			t.Fatal("profile missing bot client ID")
		}
	})
	t.Run("server", func(t *testing.T) {
		if serverKey == "" {
			t.Skip("server key not configured")
		}
		client, err := discordbots.NewServerClient(discordbots.Config{APIKey: serverKey})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		profile, err := client.Profile(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if profile.Server.GuildID == "" {
			t.Fatal("profile missing server guild ID")
		}
	})
}
