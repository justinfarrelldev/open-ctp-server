package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedGoalMovementActualRemainingGarrisonAndOrdinaryAtomicProposalAcrossRestart(t *testing.T) {
	fixture := ownGoalMovementFixture()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 300, Health: 10, MaxFuel: 500}, Units: fixture.Projection.Rules.Units, Production: []rules.RuntimeProduction{{ID: "A", Kind: "unit"}, {ID: "B", Kind: "unit"}, {ID: "WALL", Kind: "building", OriginalDefense: &rules.RuntimeBuildingDefense{Version: rules.OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: 5}}}, Governments: []rules.RuntimeGovernmentDefinition{{ID: "G", DefenseCoef: 1, OriginalDefense: &rules.RuntimeGovernmentDefense{Version: rules.OriginalCityDefenseVersion}}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	spent := false
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own", GovernmentID: "G"}, {ID: "enemy"}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: strings.Repeat("b", 64)}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Cities: []engine.City{{ID: "city", OwnerID: "own", TileID: "t0", Population: 1, Happiness: 100, Buildings: []engine.Building{{ID: "WALL"}}}}, Armies: []engine.Army{{ID: "stack", OwnerID: "own", UnitIDs: []string{"a", "b"}}, {ID: "reserve", OwnerID: "own", UnitIDs: []string{"c", "d"}}}}
	for index, id := range []string{"t0", "t1", "t2", "t3"} {
		state.Tiles = append(state.Tiles, engine.Tile{ID: id, X: index, Terrain: engine.TerrainPlains, Open: true})
	}
	state.Tiles = append(state.Tiles, engine.Tile{ID: "other", X: 20, Terrain: engine.TerrainPlains, Open: true})
	for index, unit := range fixture.Projection.Units {
		owned := engine.Unit{ID: unit.ID, TypeID: unit.TypeID, OwnerID: "own", ArmyID: "stack", TileID: "t0", Domain: engine.DomainLand, Movement: 100, MaxMovement: 300, FirstMove: &spent, Health: unit.Health, MaxHealth: 10, Firepower: 1, VisibilityRange: 3, Fuel: 400, MaxFuel: 500}
		state.Units = append(state.Units, owned)
		owned.ID = []string{"c", "d"}[index]
		owned.ArmyID = "reserve"
		state.Units = append(state.Units, owned)
	}
	state.Units = append(state.Units, engine.Unit{ID: "enemy", TypeID: "A", OwnerID: "enemy", TileID: "other", Domain: engine.DomainLand, Movement: 100, MaxMovement: 300, Health: 10, MaxHealth: 10})
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: hash, CatalogHash: strings.Repeat("b", 64), Projection: p, EventSequence: state.EventSequence}
		for index := range state.AIControl.Players {
			if state.AIControl.Players[index].PlayerID == "own" {
				in.Work = &state.AIControl.Players[index]
			}
		}
		return in
	}
	in := input()
	model, err := retail.NewObserverAnalysis(context.Background(), retail.AnalysisObservation{ViewerID: "own", Grid: retail.AnalysisGridConfig{Width: in.Projection.World.Width, Height: in.Projection.World.Height, Resolution: 1}, Relations: []retail.AnalysisRelation{{PlayerID: "own", Contact: true, Allied: true, Neutral: true}}})
	if err != nil {
		t.Fatal(err)
	}
	relative, known := model.At(0, 0)
	if !known {
		t.Fatal("own observed threat model unavailable")
	}
	threats := map[string]retail.GarrisonThreatObservation{"city": {Value: float64(relative.Threat), Known: true, Estimated: true}}
	policy := &retail.CityGarrisonPolicy{Defensive: 1, Ranged: 1, DefenseMatch: 1}
	garrisons, err := ObserveOwnedCityGarrisons(context.Background(), in, policy, threats)
	if err != nil || len(garrisons) != 1 {
		t.Fatal(err)
	}
	cache := &garrisons[0]
	if cache.Current.State != (retail.GarrisonState{Count: 4, Strength: 52}) || cache.Needed.State != (retail.GarrisonState{Count: 2, Strength: 0}) || !cache.Needed.Estimated {
		t.Fatal("actual source garrison setup/slave/policy/observed relative threat did not drive movement")
	}
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || decision.Command == nil || decision.Garrison.Update == nil || decision.Garrison.Update.State != (retail.GarrisonState{Count: 2, Strength: 26}) {
		t.Fatalf("actual current own guarded departure=%+v %v", decision, err)
	}
	// Explicit test-only envelope proves shared ordinary atomicity, not a claim
	// that the complete source cached-garrison producer/controller is integrated.
	proposalRaw, err := json.Marshal(decision.Garrison.Update)
	if err != nil {
		t.Fatal(err)
	}
	workRaw, err := json.Marshal(map[string]any{"schema": engine.AIControllerVersion, "garrison_proposal_fixture": proposalRaw})
	if err != nil {
		t.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork("own", 12, 1, workRaw)
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "guarded-goal-move", ActorPlayerID: "own", Type: decision.Command.Type, Payload: decision.Command.Payload, AI: &engine.AIWorkTransition{Next: work}}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("garrison-move"), RNG: noSettlementCheckpointRNG{}}
	bad := command
	bad.Payload = []byte(`{"unit_id":"a","path":["absent"]}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 || cache.Current.State.Count != 4 {
		t.Fatal("rejected mechanics committed/deducted proposed source garrison")
	}
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale departure work CAS applied twice")
	}
	canonical, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(canonical)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range state.Units {
		if unit.ID == "a" || unit.ID == "b" {
			if unit.TileID != "t1" || unit.Movement != 0 || unit.Fuel != 300 {
				t.Fatal("ordinary guarded army prefix granted budget/fuel")
			}
		} else if unit.OwnerID == "own" && (unit.TileID != "t0" || unit.Movement != 100 || unit.Fuel != 400) {
			t.Fatal("remaining actual garrison moved/spent resources")
		}
	}
	in = input()
	var workRoot map[string]json.RawMessage
	if err := json.Unmarshal(in.Work.Data, &workRoot); err != nil {
		t.Fatal(err)
	}
	var proposalBytes []byte
	if err := json.Unmarshal(workRoot["garrison_proposal_fixture"], &proposalBytes); err != nil {
		t.Fatal(err)
	}
	var persisted retail.GarrisonObservation
	if err := json.Unmarshal(proposalBytes, &persisted); err != nil || persisted.State != (retail.GarrisonState{Count: 2, Strength: 26}) || !persisted.Known {
		t.Fatal("accepted ordinary garrison proposal did not survive exact canonical restart")
	}
	frame, err := prepareOwnedResourceFrame(context.Background(), in.Projection)
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range frame.roster.Agents {
		if agent.Agent.ID == "army:reserve" {
			if agent.Agent.Strength.Defenders != 2 || agent.Agent.Strength.Defense+5*float64(agent.Agent.Strength.Defenders) != 26 {
				t.Fatal("actual remaining native defenders/HP/bonus contradicted proposal")
			}
		}
	}
	planner, err = NewOwnedGoalMovementPlanner(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planner.Plan(context.Background(), "army:reserve", "t3", cache); err == nil {
		t.Fatal("older-revision source cache reused after accepted departure")
	}
	refreshed, err := ObserveOwnedCityGarrisons(context.Background(), in, policy, threats)
	if err != nil || len(refreshed) != 1 || refreshed[0].Current != persisted {
		t.Fatal("fresh actual source garrison producer disagreed with accepted persisted remainder")
	}
	cache = &refreshed[0]
	blocked, err := planner.Plan(context.Background(), "army:reserve", "t3", cache)
	if err != nil || !blocked.Known || blocked.Status != retail.TaskFailed || blocked.Command != nil || blocked.Garrison.Update != nil {
		t.Fatal("accepted source remainder allowed the last required city garrison to leave")
	}
}
