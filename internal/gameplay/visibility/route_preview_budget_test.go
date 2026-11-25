package visibility

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRoutePreviewUsesExactCurrentMovementWithoutInventedNativeReset(t *testing.T) {
	p := routePreviewProjection()
	p.Units[0].TypeID = "warrior"
	p.Rules.Units = []rules.RuntimeUnitDefinition{{ID: "warrior", Movement: 100, NativeMovement: &rules.RuntimeNativeUnitMovement{Maximum: 100.5}}}
	p.Units[0].NativeMovement = &engine.NativeUnitMovement{Version: rules.NativeUnitMovementVersion, Current: 100.5}
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "partial" || len(result.Legs) != 1 || result.Legs[0].OwnerTurnOffset != 0 {
		t.Fatal("preview invented native reset or discarded known current movement", result, err)
	}
}

func TestRoutePreviewSourceFuelChecksDestinationBeforeReportingSafeLeg(t *testing.T) {
	p := routePreviewProjection()
	p.Rules.NativeNuclearAttack = &rules.RuntimeNativeNuclearAttack{Version: rules.NativeNuclearAttackVersion, NonSpaceFuelCost: 100}
	p.Units[0].Fuel = &UnitFuelProjection{Remaining: 100, Maximum: 300}
	p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectNoFuelThenCrash}}
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 1, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	p.routeSourceRefuel = map[string]bool{}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "blocked" || len(result.Legs) != 0 {
		t.Fatal("fuel-crash step advertised as safe", result, err)
	}
	p.routeSourceRefuel["1,1"] = true
	result, err = PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "complete" || len(result.Legs) != 1 || result.Legs[0].OwnerTurnOffset != 0 {
		t.Fatal("verified destination refuel did not preserve step", result, err)
	}
}

func TestRoutePreviewRefuelsOnlyAtObservedOwnedFacility(t *testing.T) {
	p := routePreviewProjection()
	p.Units[0].Fuel = &UnitFuelProjection{Remaining: 0, Maximum: 200}
	p.Cities = []CityProjection{{ID: "home", OwnerID: "own", TileID: "0,1"}}
	p.routeRefuel = map[string]bool{"0,1": true}
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result.Status != "partial" || len(result.Legs) != 2 || result.Legs[0].OwnerTurnOffset != 1 || result.Legs[1].OwnerTurnOffset != 2 {
		t.Fatal("preview must wait for refuel and stop after consuming the known budget", result, err)
	}
}

func TestRoutePreviewBindingKnowledgeAndFutureBudgets(t *testing.T) {
	for _, scenario := range []string{"stale-revision", "stale-rules", "foreign", "unknown-target", "stale-target", "unknown-no-prefix", "blocked", "at-origin", "spent-current", "slow-group", "transport", "fuel"} {
		t.Run(scenario, func(t *testing.T) {
			p := routePreviewProjection()
			q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
			want := "complete"
			firstOffset := 0
			switch scenario {
			case "stale-revision":
				q.ExpectedRevision--
			case "stale-rules":
				q.ContentHash = "other"
			case "foreign":
				p.Units[0].OwnerID = "foreign"
			case "unknown-target":
				p.Tiles = p.Tiles[:len(p.Tiles)-6]
				want = "partial"
			case "stale-target":
				for i := range p.Tiles {
					if p.Tiles[i].ID == "4,1" {
						p.Tiles[i].Stale = true
					}
				}
				want = "partial"
			case "unknown-no-prefix":
				for _, tile := range p.Tiles {
					if tile.ID == "0,1" {
						p.Tiles = []TileProjection{tile}
						break
					}
				}
				want = "unknown"
			case "blocked":
				for i := range p.Tiles {
					if p.Tiles[i].X == 2 {
						p.Tiles[i].Planning.Accessible = false
					}
				}
				want = "blocked"
			case "at-origin":
				q.TargetX = 0
				q.TargetY = 1
			case "spent-current":
				spent := false
				p.Units[0].Movement = 0
				p.Units[0].FirstMove = &spent
				firstOffset = 1
			case "slow-group":
				p.Units[0].ArmyID = "group"
				slow := p.Units[0]
				slow.ID = "slow"
				slow.Movement = 0
				spent := false
				slow.FirstMove = &spent
				p.Units = append(p.Units, slow)
				firstOffset = 1
			case "transport":
				p.Units[0].TransportID = "carrier"
				want = "unavailable"
			case "fuel":
				p.Units[0].Fuel = &UnitFuelProjection{Remaining: 2, Maximum: 5}
				want = "blocked"
			}
			before := mustProjectionJSON(t, p)
			result, err := PreviewMovementRoute(context.Background(), p, q)
			if scenario == "stale-revision" || scenario == "stale-rules" {
				if !errors.Is(err, ErrStaleRoutePreview) || result != nil {
					t.Fatal("stale snapshot granted forecast", result, err)
				}
				return
			}
			if scenario == "foreign" {
				if err == nil || result != nil {
					t.Fatal("foreign unit granted route", result, err)
				}
				return
			}
			if err != nil || result == nil || result.Status != want {
				t.Fatal("wrong route knowledge/status", result, err, want)
			}
			if want == "partial" {
				if len(result.Legs) == 0 {
					t.Fatal("reachable observed frontier prefix withheld")
				}
				for n, leg := range result.Legs {
					if leg.TileID == "4,1" || leg.OwnerTurnOffset != n {
						t.Fatal("partial prefix included unknown target or wrong turn", leg)
					}
				}
			} else if want != "complete" || scenario == "at-origin" {
				if len(result.Legs) != 0 {
					t.Fatal("unsupported/unknown/zero route invented legs")
				}
			} else {
				for n, leg := range result.Legs {
					if leg.OwnerTurnOffset != n+firstOffset {
						t.Fatal("group/current budget turn marker wrong", n, leg)
					}
				}
			}
			if !reflect.DeepEqual(before, mustProjectionJSON(t, p)) {
				t.Fatal("query mutated input")
			}
		})
	}
}
