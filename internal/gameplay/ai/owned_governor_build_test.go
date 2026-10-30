package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedGovernorBuildFixture(t *testing.T) (engine.State, *OriginalGovernorBuildPolicy) {
	t.Helper()
	ctx := context.Background()
	program := governorBuildProgram(t, false)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	state := ownedCarrierTaskState(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	for i := range runtime.Units {
		switch runtime.Units[i].ID {
		case "carrier":
			runtime.Units[i].ID = "U0"
			runtime.Units[i].ProductionCost = 5
		case "plane":
			runtime.Units[i].ID = "U1"
			runtime.Units[i].ProductionCost = 10
		}
	}
	for i := range runtime.Production {
		switch runtime.Production[i].ID {
		case "carrier":
			runtime.Production[i].ID = "U0"
		case "plane":
			runtime.Production[i].ID = "U1"
		}
	}
	for i := range state.Units {
		switch state.Units[i].TypeID {
		case "carrier":
			state.Units[i].TypeID = "U0"
		case "plane":
			state.Units[i].TypeID = "U1"
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	state.Cities = []engine.City{{ID: "city", OwnerID: "own", TileID: "home", Population: 1, Happiness: 100}}
	return state, policy
}
func TestOwnedGovernorBoundSourceChoiceQueuesExactActualEligibleItemWithoutResourceBypass(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	city := in.Projection.Cities[0]
	if city.ProductionOptions == nil || city.ProductionOptions.Status != "complete" {
		t.Fatal("actual owner eligibility unavailable")
	}
	input := retail.CityBuildInput{Inventory: retail.GovernorDemandInput{Units: []retail.GovernorUnit{{ID: "U0", ShieldCost: 5}, {ID: "U1", ShieldCost: 10}}}, City: retail.GovernorBuildContext{Robot: true, AdjacentOcean: true}, Buildings: []retail.BuildAvailability{{ID: "B0"}, {ID: "B1"}}, Wonders: []retail.BuildAvailability{{ID: "W0"}}}
	for _, id := range []string{"U0", "U1"} {
		allowed := false
		for _, item := range city.ProductionOptions.Items {
			allowed = allowed || item.Kind == engine.ProductionUnit && item.ID == id
		}
		input.City.Availability = append(input.City.Availability, retail.BuildAvailability{ID: id, Player: allowed, City: allowed})
	}
	input.Demand.Roles[retail.RoleAir] = retail.UnitRoleDemand{BestID: "U1", Desired: 2}
	input.Demand.Roles[retail.RoleDefense] = retail.UnitRoleDemand{BestID: "U0", Desired: 5}
	choice, err := policy.ChooseCityBuild(input, retail.CityRanks{Production: .5})
	if err != nil || choice.Choice.ItemID != "U0" || choice.Choice.Role != retail.RoleDefense {
		t.Fatal("source maximum production deficit literal changed", err)
	}
	step, err := PlanOwnedGovernorProduction(ctx, in, "city", choice)
	if err != nil || !step.Known || step.Command == nil || step.Command.Type != engine.CommandQueueProduction {
		t.Fatalf("source eligible queue command %+v/%v", step, err)
	}
	var payload engine.QueueProductionPayload
	if err := json.Unmarshal(step.Command.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.CityID != "city" || payload.Item.ID != "U0" || payload.Item.Cost != 5 || payload.Item.Kind != engine.ProductionUnit {
		t.Fatal("native build item invented/ignored actual ordinary cost")
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("governor-build"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "source-build", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload}
	bad := command
	bad.Payload = []byte(`{"city_id":"missing","item":{"id":"U0"}}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("invalid owner city accepted")
	}
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = engine.DecodeCanonicalStateJSON(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Cities[0].Queue) != 1 || next.Cities[0].Queue[0].ID != "U0" || next.Cities[0].Queue[0].Cost != 5 || next.Cities[0].StoredProduction != state.Cities[0].StoredProduction || len(next.Units) != len(state.Units) {
		t.Fatal("queue suggestion created units/resources or lost actual ordinary queue")
	}
	busy, err := PlanOwnedGovernorProduction(ctx, ownedRallyPassInput(t, next), "city", choice)
	if err != nil || !busy.Known || busy.Command != nil {
		t.Fatal("normal governor appended/replaced existing native queue")
	}
	// Unavailable eligibility and an unadvertised choice cannot be converted to
	// native buildability, even with a valid static catalog pin.
	originalOptions := in.Projection.Cities[0].ProductionOptions
	for _, corrupt := range []func(*engine.ProductionOptions){func(o *engine.ProductionOptions) { o.Revision++ }, func(o *engine.ProductionOptions) { o.CityID = "foreign" }, func(o *engine.ProductionOptions) { o.ContentHash = "foreign" }, func(o *engine.ProductionOptions) { o.Operation = "replace" }} {
		badOptions := *originalOptions
		corrupt(&badOptions)
		in.Projection.Cities[0].ProductionOptions = &badOptions
		if _, err := PlanOwnedGovernorProduction(ctx, in, "city", choice); err == nil {
			t.Fatal("unbound eligibility context became source queue permission")
		}
	}
	in.Projection.Cities[0].ProductionOptions = originalOptions
	unadvertised := choice
	unadvertised.Choice.ItemID = "unadvertised"
	noBuild, err := PlanOwnedGovernorProduction(ctx, in, "city", unadvertised)
	if err != nil || !noBuild.Known || noBuild.Command != nil {
		t.Fatal("unadvertised native unit bypassed ordinary eligibility")
	}
	in.Projection.Cities[0].ProductionOptions = nil
	unknown, err := PlanOwnedGovernorProduction(ctx, in, "city", choice)
	if err != nil || unknown.Known || unknown.Command != nil {
		t.Fatal("missing own eligibility defaulted legal")
	}
	choice.CatalogHash = "foreign"
	if _, err := PlanOwnedGovernorProduction(ctx, in, "city", choice); err == nil {
		t.Fatal("foreign static governor program produced ordinary command")
	}
}
