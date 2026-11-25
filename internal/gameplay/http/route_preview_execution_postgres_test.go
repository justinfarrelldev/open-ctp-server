package gameplayhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestRoutePreviewActualOrdinaryRetainedExecutionFollowsForecastLegsAcrossRestarts(t *testing.T) {
	dsn := os.Getenv("GAMEPLAY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select disposable TEMP-only PostgreSQL")
	}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			db, err := sqlx.Connect("postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			s := routePreviewSQLState(t, mode)
			s.Units = append(s.Units, engine.Unit{ID: "other", TypeID: "walker", OwnerID: "account-8", TileID: "4,2", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10})
			routeSQLTables(t, db, s)
			ids, rng := &routeSQLIDs{}, &routeSQLRNG{}
			sources := engine.Sources{Clock: routeSQLClock{}, IDs: ids, RNG: rng}
			q := visibility.RoutePreviewRequest{UnitID: "walker", TargetX: 4, TargetY: 1, ExpectedRevision: s.Revision, ContentHash: s.Rules.ContentHash}
			status, body := routePreviewSQLCall(t, db, sources, 7, q)
			if status != http.StatusOK {
				t.Fatal(status, string(body))
			}
			var preview visibility.UnitRoutePreview
			if err := json.Unmarshal(body, &preview); err != nil {
				t.Fatal(err)
			}
			at := 0
			last := "0,1"
			lastTurn := s.Phase.Turn
			check := func() {
				t.Helper()
				state := routeSQLRead(t, db)
				if len(state.Units) != 2 {
					t.Fatal("ordinary noncombat route changed physical cohort")
				}
				tile := ""
				for _, unit := range state.Units {
					if unit.ID == "walker" {
						tile = unit.TileID
					}
				}
				if tile == "" {
					t.Fatal("ordinary actor disappeared")
				}
				// Simultaneous closeout can execute the queued CURRENT budget
				// then a genuine next-owner-begin budget in the same receipt.
				// Sequential/long-turn receipts expose every individual leg.
				allowed := 1 + max(0, state.Phase.Turn-lastTurn)
				lastTurn = state.Phase.Turn
				if tile == last {
					return
				}
				landed := -1
				for n := at; n < len(preview.Legs); n++ {
					if preview.Legs[n].TileID == tile {
						landed = n
						break
					}
				}
				if landed < at || landed+1-at > allowed {
					t.Fatal("ordinary execution diverged from forecast/persisted owner budgets", at, tile, allowed, preview.Legs)
				}
				last = tile
				at = landed + 1
				if rng.calls != 0 {
					t.Fatal("noncombat route drew RNG")
				}
			}
			current := routeSQLRead(t, db)
			status, body = routeSQLCommand(t, db, sources, 7, "set-movement-order", current.Revision, "ordinary-route", json.RawMessage(`{"unit_id":"walker","target_x":4,"target_y":1}`))
			if status != http.StatusOK {
				t.Fatal("ordinary retained command unavailable", status, string(body))
			}
			check()
			if status, _ := routePreviewSQLCall(t, db, sources, 7, q); status != http.StatusConflict {
				t.Fatal("persisted command did not invalidate the old forecast revision", status)
			}
			// Follow the ACTUAL persisted policy stage/actor, including the
			// fixture's genuine hybrid conflict component, not assumed planning.
			for command := 0; command < 64 && at < len(preview.Legs); command++ {
				current = routeSQLRead(t, db)
				actor := ""
				endRoute := "round-complete"
				if mode == "sequential" || mode == "long_turn" || current.Policy.Stage == "conflict" {
					actor = current.Phase.ActivePlayerOrder[current.Phase.ActivePlayerIndex]
					if mode != "long_turn" {
						endRoute = "pass"
					}
				} else {
					for _, id := range current.Phase.ActivePlayerOrder {
						closed := false
						for _, ended := range current.Policy.EarlyEnds {
							closed = closed || ended == id
						}
						if !closed {
							actor = id
							break
						}
					}
				}
				if actor == "" {
					t.Fatal("ordinary policy has no eligible closeout actor")
				}
				account, err := strconv.Atoi(strings.TrimPrefix(actor, "account-"))
				if err != nil {
					t.Fatal(err)
				}
				status, body = routeSQLCommand(t, db, sources, account, endRoute, current.Revision, fmt.Sprintf("route-end-%d-%s", command, actor), json.RawMessage(`{}`))
				if status != http.StatusOK {
					t.Fatal("ordinary persisted policy boundary unavailable", status, string(body))
				}
				check()
			}
			if at != len(preview.Legs) || last != "4,1" {
				t.Fatal("ordinary retained journey failed complete route", at, last, preview.Legs)
			}
		})
	}
}
