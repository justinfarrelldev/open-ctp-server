package ai

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"strings"
	"testing"
	"time"
)

func actualNativePartyState(t *testing.T) (engine.State, string) {
	t.Helper()
	fixture := ownedOrderFixture()
	definitions := fixture.Projection.Rules.Units
	for i := range definitions {
		definitions[i].Domain = engine.DomainLand
		definitions[i].Movement = 300
		definitions[i].Strength = 1
		definitions[i].Armor = 1
		definitions[i].OrderAbilities = &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{"ThrowParty"}}
	}
	distance := 1
	rt := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, UnitActionStateVersion: rules.OriginalUnitActionStateVersion, OrderSchemaVersion: rules.OriginalOrderSchemaVersion, OrderBindingsVersion: rules.OriginalOrderBindingsVersion, OrderBindings: []rules.RuntimeOrderBinding{{Command: engine.CommandThrowParty, OrderID: "ORDER_THROW_PARTY"}}, Orders: []rules.RuntimeOrderDefinition{{ID: "ORDER_THROW_PARTY", SourceIndex: 0, EventName: "ThrowPartyOrder", Gold: 500, Move: 100, Range: &distance, TargetPretest: []string{"EnemyCity"}, UnitPretest: []string{"ThrowParty"}}}, Constants: rules.RuntimeConstants{SpecialActionMoveCost: 100}, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 300, Health: 10}, Units: definitions, Production: []rules.RuntimeProduction{{ID: "A", Kind: "unit"}, {ID: "B", Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	first := false
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own", Gold: 1000}, {ID: "enemy"}}, Tiles: []engine.Tile{{ID: "tile", Terrain: engine.TerrainPlains, Open: true}, {ID: "target", X: 1, Terrain: engine.TerrainPlains, Open: true}}, Cities: []engine.City{{ID: "foreign", OwnerID: "enemy", TileID: "target", Population: 1, Happiness: 100}}, Units: []engine.Unit{{ID: "diplomat", TypeID: "A", OwnerID: "own", TileID: "tile", Domain: engine.DomainLand, Movement: 300, MaxMovement: 300, FirstMove: &first, ActionState: engine.NewUnitActionState(&rt), Health: 3, MaxHealth: 10, Firepower: 1, VisibilityRange: 3, Effects: []engine.Effect{{Kind: engine.EffectThrowParty}}}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}}
	return state, hash
}
func TestActualNativeOrderPreviewOrdinarySinglePartyPaymentAndSpentResultAcrossRestart(t *testing.T) {
	state, hash := actualNativePartyState(t)
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		return ControllerInput{GameID: 41, Version: engine.AIControllerVersion, RulesHash: hash, CatalogHash: strings.Repeat("b", 64), Projection: p}
	}
	before := input()
	if before.Projection.Rules.OrderBindingsVersion != rules.OriginalOrderBindingsVersion {
		t.Fatal("actual native shared-command binding was not public/pinned")
	}
	tester, err := NewOwnedOrderTester(context.Background(), before)
	if err != nil {
		t.Fatal(err)
	}
	targetValid := false
	for _, city := range before.Projection.Cities {
		if !city.Stale && city.ID == "foreign" && city.TileID == "target" {
			targetValid = true
		}
	}
	if !targetValid {
		t.Fatal("actual observer city prerequisite missing")
	}
	target, err := tester.ObserveTarget(context.Background(), "unit:diplomat", "ORDER_THROW_PARTY", retail.OrderArmy, "target")
	if err != nil {
		t.Fatal(err)
	}
	result, err := tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
		t.Fatalf("actual current ordinary native order result %+v/%v", result, err)
	}
	payload, _ := json.Marshal(engine.SpecialActionPayload{UnitID: "diplomat", CityID: "foreign"})
	cmd := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-native-party", ActorPlayerID: "own", Type: engine.CommandThrowParty, Payload: payload}
	next, _, _, err := engine.Apply(state, cmd, state.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-party"), RNG: noSettlementCheckpointRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(canonical)
	if err != nil {
		t.Fatal(err)
	}
	for _, nation := range state.Nations {
		if nation.ID == "own" && nation.Gold != 500 {
			t.Fatal("ordinary native event charged legacy100 or duplicate1000 rather than one500")
		}
	}
	after := input()
	tester, err = NewOwnedOrderTester(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tester.Test(context.Background(), target); err == nil {
		t.Fatal("pre-action native target frame reused after accepted command/restart")
	}
	target, err = tester.ObserveTarget(context.Background(), "unit:diplomat", "ORDER_THROW_PARTY", retail.OrderArmy, "target")
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderNoMovement {
		t.Fatalf("actual spent actor/remaining500 did not produce native NO_MOVEMENT after restart %+v/%v", result, err)
	}
	if state.Units[0].Movement != 200 || !*state.Units[0].ActionState.UsedSpecial {
		t.Fatal("source price/readiness observation is not backed by actual command state")
	}
}
