package gameplayhttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func routePreviewSQLState(t *testing.T, mode string) engine.State {
	t.Helper()
	fixture, err := rules.ServerOwnedSyntheticRuleset("score_2300")
	if err != nil {
		t.Fatal(err)
	}
	r, err := rules.CompileRuntime(fixture.CanonicalJSON, fixture.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.Movement = rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}, {ID: engine.TerrainOcean, Cost: 100, Domains: []string{engine.DomainSea}}}}
	r.Units = []rules.RuntimeUnitDefinition{{ID: "walker", Domain: engine.DomainLand, Movement: 100, Health: 10, ProductionCost: 100}}
	r.Production = []rules.RuntimeProduction{{ID: "walker", Kind: engine.ProductionUnit, Cost: 100}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s := engine.State{
		SchemaVersion: engine.StateSchemaV1,
		Rules:         engine.RulesPin{Version: fixture.CompatibilityVersion, ContentHash: hash, Definitions: raw},
		Phase:         engine.PhaseState{Mode: mode, ModeVersion: "turn-policy-v1", Turn: 1},
		RNG:           []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}},
	}
	actors := []string{"account-7", "account-8"}
	if mode == "hybrid" {
		actors = append(actors, "account-9")
		s.Policy.Stage = "conflict"
		s.Policy.Components = [][]string{actors}
		s.Policy.Wars = []engine.TurnPolicyWar{{A: actors[0], B: actors[2]}, {A: actors[1], B: actors[2]}}
	}
	for _, actor := range actors {
		nation := "nation-" + actor
		s.Players = append(s.Players, engine.Player{ID: actor, NationID: nation, Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
		s.Nations = append(s.Nations, engine.Nation{ID: nation})
	}
	s.Phase.ActivePlayerOrder = actors
	fresh := true
	s.Units = []engine.Unit{{ID: "walker", TypeID: "walker", OwnerID: "account-7", TileID: "0,1", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, FirstMove: &fresh, Health: 10, MaxHealth: 10, VisibilityRange: 5}}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			terrain := engine.TerrainPlains
			if x == 2 && y == 1 {
				terrain = engine.TerrainOcean
			}
			s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: terrain, Open: true})
		}
	}
	if err := engine.ValidateState(s); err != nil {
		t.Fatal(err)
	}
	return s
}
func routePreviewSQLCall(t *testing.T, db *sqlx.DB, sources engine.Sources, actor int, q visibility.RoutePreviewRequest) (int, []byte) {
	t.Helper()
	fields := map[string]any{"session_id": actor, "expected_revision": q.ExpectedRevision, "content_hash": q.ContentHash, "unit_id": q.UnitID, "target_x": q.TargetX, "target_y": q.TargetY}
	return routeSQLCall(t, db, sources, "route-preview", fields)
}
func TestRoutePreviewActualHTTPFourModesReadOnlyBoundStaleOwnership(t *testing.T) {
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
			routeSQLTables(t, db, s)
			ids, rng := &routeSQLIDs{}, &routeSQLRNG{}
			sources := engine.Sources{Clock: routeSQLClock{}, IDs: ids, RNG: rng}
			before := routeSQLDigest(t, db)
			q := visibility.RoutePreviewRequest{UnitID: "walker", TargetX: 4, TargetY: 1, ExpectedRevision: s.Revision, ContentHash: s.Rules.ContentHash}
			status, body := routePreviewSQLCall(t, db, sources, 7, q)
			if status != http.StatusOK {
				t.Fatal("authoritative read endpoint unavailable", status, string(body))
			}
			var result visibility.UnitRoutePreview
			if err := json.Unmarshal(body, &result); err != nil {
				t.Fatal(err)
			}
			if result.Status != "complete" || len(result.Legs) != 4 || result.PlayerID != "account-7" || result.Revision != s.Revision || result.ContentHash != q.ContentHash {
				t.Fatal("wrong route snapshot", result)
			}
			for n, leg := range result.Legs {
				if leg.TileID == "2,1" || leg.OwnerTurnOffset != n {
					t.Fatal("bad detour/turn indicator", leg)
				}
			}
			status, again := routePreviewSQLCall(t, db, sources, 7, q)
			if status != http.StatusOK || !bytes.Equal(body, again) {
				t.Fatal("fresh read changed stable snapshot")
			}
			q.ExpectedRevision++
			status, _ = routePreviewSQLCall(t, db, sources, 7, q)
			if status != http.StatusConflict {
				t.Fatal("stale route accepted", status)
			}
			q.ExpectedRevision--
			q.ContentHash = "stale-pinned-rules"
			status, _ = routePreviewSQLCall(t, db, sources, 7, q)
			if status != http.StatusConflict {
				t.Fatal("wrong rules hash accepted", status)
			}
			q.ContentHash = s.Rules.ContentHash
			status, _ = routePreviewSQLCall(t, db, sources, 8, q)
			if status != http.StatusUnprocessableEntity {
				t.Fatal("foreign route subject accepted", status)
			}
			status, _ = routePreviewSQLCall(t, db, sources, 99, q)
			if status != http.StatusForbidden {
				t.Fatal("outsider route read accepted", status)
			}
			if before != routeSQLDigest(t, db) || ids.calls != 0 || rng.calls != 0 {
				t.Fatal("read route mutated state/receipt/events/outbox or drewIDs/RNG")
			}
		})
	}
}
