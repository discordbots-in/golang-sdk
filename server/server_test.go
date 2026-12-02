package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/discordbots-in/golang-sdk/api"
	"github.com/discordbots-in/golang-sdk/server"
)

type routeFixture struct {
	method, path, body, data string
}

func (f routeFixture) config(t *testing.T, resourceID string) api.Config {
	t.Helper()
	const key = "srv_sec_test"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != f.method || r.URL.Path != f.path {
			t.Errorf("got %s %s, want %s %s", r.Method, r.URL.Path, f.method, f.path)
		}
		if r.Header.Get("X-API-Key") != key || r.Header.Get("Accept") != "application/json" {
			t.Error("incorrect X-API-Key or Accept header")
		}
		if f.body != "" && r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing JSON Content-Type")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != f.body {
			t.Errorf("body = %q, %v, want %q", body, err, f.body)
		}
		io.WriteString(w, `{"success":true,"data":`+f.data+`}`)
	}))
	t.Cleanup(srv.Close)
	return api.Config{
		APIKey:          key,
		BaseURL:         srv.URL,
		HTTPClient:      srv.Client(),
		ResourceID:      resourceID,
		UseAPIKeyHeader: true,
	}
}

func TestServerRoutes(t *testing.T) {
	for _, target := range []string{"", "/listing_123"} {
		base := "/api/v1/servers" + target
		newClient := func(t *testing.T, route routeFixture) *server.Client {
			t.Helper()
			c, err := server.New(route.config(t, strings.TrimPrefix(target, "/")))
			if err != nil {
				t.Fatal(err)
			}
			return c
		}

		t.Run("ServerProfile"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "GET", path: base,
				data: `{"server":{"guildId":"43","vanity":null}}`,
			})
			got, err := c.Profile(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Server.GuildID != "43" || got.Server.Vanity != nil {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("ServerStats"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "POST", path: base + "/stats",
				body: `{"memberCount":3}`,
				data: `{"serverId":"srv_3","memberCount":3}`,
			})
			got, err := c.UpdateStats(context.Background(), server.Stats{MemberCount: 3})
			if err != nil {
				t.Fatal(err)
			}
			if got.ServerID != "srv_3" || got.MemberCount != 3 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("ServerStatsZeroOnline"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "POST", path: base + "/stats",
				body: `{"memberCount":0,"onlineCount":0}`,
				data: `{"serverId":"srv_3","memberCount":0,"onlineCount":0}`,
			})
			zero := 0
			got, err := c.UpdateStats(context.Background(), server.Stats{OnlineCount: &zero})
			if err != nil {
				t.Fatal(err)
			}
			if got.MemberCount != 0 || got.OnlineCount != 0 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})

		t.Run("ServerVote"+target, func(t *testing.T) {
			c := newClient(t, routeFixture{
				method: "GET", path: base + "/votes/123456789012345678",
				data: `{"hasVoted":false,"lastVotedAt":null}`,
			})
			got, err := c.CheckVote(context.Background(), "123456789012345678")
			if err != nil {
				t.Fatal(err)
			}
			if got.HasVoted || got.LastVotedAt != nil {
				t.Fatalf("unexpected response: %+v", got)
			}
		})
	}
}
