package bot_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/discordbots-in/golang-sdk/api"
	"github.com/discordbots-in/golang-sdk/bot"
)

type routeFixture struct {
	method, path, body, data string
}

func (f routeFixture) config(t *testing.T, resourceID string) api.Config {
	t.Helper()
	const key = "bot_sec_test"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != f.method || r.URL.Path != f.path {
			t.Errorf("got %s %s, want %s %s", r.Method, r.URL.Path, f.method, f.path)
		}
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("Accept") != "application/json" || r.Header.Get("User-Agent") != "discordbots-golang-sdk" {
			t.Error("incorrect Authorization, Accept, or User-Agent header")
		}
		if f.body != "" && r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing JSON Content-Type")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != f.body {
			t.Errorf("body = %q, %v, want %q", body, err, f.body)
		}
		if f.method == http.MethodPut {
			w.WriteHeader(http.StatusCreated)
		}
		io.WriteString(w, `{"success":true,"data":`+f.data+`}`)
	}))
	t.Cleanup(srv.Close)
	return api.Config{APIKey: key, BaseURL: srv.URL, HTTPClient: srv.Client(), ResourceID: resourceID}
}

func TestBotRoutes(t *testing.T) {
	for _, target := range []string{"", "/listing_123"} {
		base := "/api/v1/bots" + target
		newClient := func(t *testing.T, route routeFixture) *bot.Client {
			t.Helper()
			c, err := bot.New(route.config(t, strings.TrimPrefix(target, "/")))
			if err != nil {
				t.Fatal(err)
			}
			return c
		}

		t.Run("BotProfile"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "GET", path: base,
				data: `{"bot":{"clientId":"42","status":"APPROVED","votesCount":5},"votes":{"total":5,"last7Days":3,"last30Days":5}}`,
			})
			got, err := c.Profile(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Bot.ClientID != "42" || got.Bot.Status != "APPROVED" || got.Bot.VotesCount != 5 || got.Votes.Total != 5 || got.Votes.Last7Days != 3 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("SyncCommands"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "PUT", path: base + "/commands",
				body: `[{"name":"play","description":"Play"}]`,
				data: `{"count":1}`,
			})
			got, err := c.SyncCommands(context.Background(), []bot.Command{{Name: "play", Description: "Play"}})
			if err != nil {
				t.Fatal(err)
			}
			if got.Count != 1 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("SyncCommandsNil"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "PUT", path: base + "/commands",
				body: `[]`,
				data: `{"count":0,"commands":[]}`,
			})
			got, err := c.SyncCommands(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Count != 0 || len(got.Commands) != 0 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("BotVote"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "GET", path: base + "/votes/123456789012345678",
				data: `{"hasVoted":true,"multiplier":2}`,
			})
			got, err := c.CheckVote(context.Background(), "123456789012345678")
			if err != nil {
				t.Fatal(err)
			}
			if !got.HasVoted || got.Multiplier != 2 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("BotStatsZeroShards"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "POST", path: base + "/stats",
				body: `{"serverCount":0,"shardCount":0}`,
				data: `{"serverCount":0,"shardCount":0}`,
			})
			zero := 0
			got, err := c.UpdateStats(context.Background(), bot.Stats{ShardCount: &zero})
			if err != nil {
				t.Fatal(err)
			}
			if got.ServerCount != 0 || got.ShardCount != 0 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("BotStatsOmitShards"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "POST", path: base + "/stats",
				body: `{"serverCount":12}`,
				data: `{"serverCount":12,"shardCount":1}`,
			})
			got, err := c.UpdateStats(context.Background(), bot.Stats{ServerCount: 12})
			if err != nil {
				t.Fatal(err)
			}
			if got.ServerCount != 12 || got.ShardCount != 1 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})
	}
}

func TestBotHeartbeat(t *testing.T) {
	for _, tc := range []struct {
		name            string
		useAPIKeyHeader bool
		resourceID      string
		wantHeader      string
		wantValue       string
	}{
		{"bearer", false, "listing_123", "Authorization", "Bearer bot_sec_test"},
		{"x-api-key", true, "", "X-API-Key", "bot_sec_test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/heartbeat" {
					t.Errorf("got %s %s, want POST /api/v1/heartbeat", r.Method, r.URL.Path)
				}
				if r.Header.Get(tc.wantHeader) != tc.wantValue {
					t.Errorf("header %s = %q, want %q", tc.wantHeader, r.Header.Get(tc.wantHeader), tc.wantValue)
				}
				io.WriteString(w, `{"discordbotId":"123456789012345678","status":"online"}`)
			}))
			defer srv.Close()

			c, err := bot.New(api.Config{
				APIKey:          "bot_sec_test",
				ResourceID:      tc.resourceID,
				MonitorBaseURL:  srv.URL,
				HTTPClient:      srv.Client(),
				UseAPIKeyHeader: tc.useAPIKeyHeader,
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.Heartbeat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.DiscordBotID != "123456789012345678" || got.Status != "online" {
				t.Fatalf("unexpected heartbeat response: %+v", got)
			}
		})
	}

	if _, err := bot.New(api.Config{APIKey: "bot_sec_test", MonitorBaseURL: "http://insecure.example"}); err == nil {
		t.Fatal("expected error for non-HTTPS MonitorBaseURL")
	}
}
