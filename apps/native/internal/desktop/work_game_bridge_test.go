package desktop

import (
	"net/http"
	"testing"

	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/domain"
)

func TestGameSceneCommandsAreScopedAndSingleUse(t *testing.T) {
	market := newWorkGameSession("market")
	c := &client.WorkController{MarketState: &domain.WorkMarketState{Maps: []domain.WorkMap{{ID: "farm", Route: "/farm", Enabled: true, Status: "idle"}, {ID: "mine", Route: "/settings", Enabled: true, Status: "idle"}, {ID: "factory", Route: factoryRoute, Status: "locked"}}}}
	visits := 0
	nav := func(route string) {
		if route != "/farm" {
			t.Fatalf("unexpected route %q", route)
		}
		visits++
	}
	command := sceneCommand{Protocol: 1, Session: market.token, Request: 1, ID: "farm", Action: "enter", Revision: "idle"}
	for _, change := range []func(*sceneCommand){func(q *sceneCommand) { q.Protocol++ }, func(q *sceneCommand) { q.Session = "expired" }, func(q *sceneCommand) { q.Request = 100 }, func(q *sceneCommand) { q.ID = "mine" }, func(q *sceneCommand) { q.ID = "factory" }, func(q *sceneCommand) { q.Action = "harvest" }, func(q *sceneCommand) { q.Revision = "stale" }} {
		q := command
		q.Request = market.last + 1
		change(&q)
		if market.command(c, "en-US", q, nav) != http.StatusConflict {
			t.Fatal("invalid command accepted")
		}
	}
	command.Request = market.last + 1
	if market.command(c, "en-US", command, nav) != http.StatusAccepted || market.command(c, "en-US", command, nav) != http.StatusConflict || visits != 1 {
		t.Fatal("duplicate navigation")
	}
	fresh := newWorkGameSession("market")
	if fresh.command(c, "en-US", command, nav) != http.StatusConflict || visits != 1 {
		t.Fatal("old session accepted after reentry")
	}
}
