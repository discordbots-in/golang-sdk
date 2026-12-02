package webhook_test

import (
	"encoding/json"
	"fmt"

	"github.com/discordbots-in/golang-sdk/webhook"
)

func ExampleEvent() {
	for _, body := range []string{
		`{"event":"TEST","type":"BOT_TEST","target":{"name":"Radio"},"message":"Connected"}`,
		`{"event":"VOTE","type":"BOT_VOTE","bot":{"name":"Radio"},"user":{"discordId":"123"},"vote":{"id":"v1","weight":2}}`,
		`{"event":"VOTE","type":"SERVER_VOTE","server":{"name":"Lounge"},"user":{"discordId":"456"},"vote":{"id":"v2","weight":1}}`,
	} {
		var event webhook.Event
		if err := json.Unmarshal([]byte(body), &event); err != nil {
			panic(err)
		}
		switch event.Type {
		case "BOT_TEST":
			fmt.Println(event.Target.Name, event.Message)
		case "BOT_VOTE":
			fmt.Println(event.Bot.Name, event.User.DiscordID, event.Vote.Weight)
		case "SERVER_VOTE":
			fmt.Println(event.Server.Name, event.User.DiscordID, event.Vote.Weight)
		}
	}
	// Output:
	// Radio Connected
	// Radio 123 2
	// Lounge 456 1
}
