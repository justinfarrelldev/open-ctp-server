package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownGoalMovementFixture() ControllerInput {
	input := ownedRallyGroupFixture()
	input.Projection.Units = input.Projection.Units[:2]
	for index := range input.Projection.Units {
		input.Projection.Units[index].ArmyID = "stack"
		input.Projection.Units[index].Domain = engine.DomainLand
		input.Projection.Rules.Units[index].Domain = engine.DomainLand
		input.Projection.Rules.Units[index].Mobility.Movement = rules.NativeMoveLand
	}
	for index := range input.Projection.Tiles {
		input.Projection.Tiles[index].Planning.Domains = []string{engine.DomainLand}
	}
	input.Projection.Cities = []visibility.CityProjection{{ID: "city", OwnerID: "own", TileID: "t0", Population: 1}}
	return input
}
func ownGoalGarrisonFixture(input ControllerInput) *OwnedCityGarrison {
	bonus := float64(5)
	return &OwnedCityGarrison{Identity: input.Identity(), Revision: input.Projection.Revision, Turn: input.Projection.Turn, CityID: "city", Current: retail.GarrisonObservation{State: retail.GarrisonState{Count: 4, Strength: 100}, Known: true}, Needed: retail.GarrisonObservation{State: retail.GarrisonState{Count: 2, Strength: 74}, Known: true}, DefenderBonus: &bonus}
}

// FollowPathToTask's current own garrison guard must run BEFORE ordinary route
// execution. Actual own two-defender defense16 plus5*2 ->26 leaves2/74.
func TestOwnedGoalMovementUsesActualOwnDefenseAndKnownGarrisonBeforeRouting(t *testing.T) {
	input := ownGoalMovementFixture()
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cache := ownGoalGarrisonFixture(input)
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || !decision.Known || decision.Command == nil || decision.Command.Type != engine.CommandMoveUnit || decision.Garrison.Update == nil || decision.Garrison.Update.State != (retail.GarrisonState{Count: 2, Strength: 74}) {
		t.Fatalf("actual guarded goal move=%+v %v", decision, err)
	}
	cache.Needed.State.Strength = 75
	decision, err = planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || !decision.Known || decision.Status != retail.TaskFailed || decision.Command != nil || decision.Garrison.Update != nil {
		t.Fatal("goal route moved a required garrison or prepared a blocked cache change")
	}
	decision, err = planner.Plan(context.Background(), "army:stack", "t3", nil)
	if err != nil || decision.Known || decision.Command != nil || decision.Garrison.Update != nil {
		t.Fatal("missing current own native garrison data became a movement permission")
	}
}
func TestOwnedGoalMovementUsesCurrentProjectedNativeBonusAndRejectsContradictoryCache(t *testing.T) {
	input := ownGoalMovementFixture()
	bonus := float64(5)
	input.Projection.Cities[0].DefenderBonus = &bonus
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cache := ownGoalGarrisonFixture(input)
	cache.DefenderBonus = nil
	bonus = 999
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || decision.Command == nil || decision.Garrison.Update == nil || decision.Garrison.Update.State.Strength != 74 {
		t.Fatal("actual current own native bonus omitted or caller mutated prepared bonus")
	}
	wrong := float64(7)
	cache.DefenderBonus = &wrong
	if _, err := planner.Plan(context.Background(), "army:stack", "t3", cache); err == nil {
		t.Fatal("cached bonus contradicted current native owner fact")
	}
}
func TestOwnedGoalMovementNeverUsesLossyDomainOrUpdatesOnNoActualDeparture(t *testing.T) {
	input := ownGoalMovementFixture()
	for index := range input.Projection.Rules.Units {
		input.Projection.Rules.Units[index].Mobility.Movement = rules.NativeMoveAir
	}
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", nil)
	if err != nil || !decision.Known || decision.Command == nil || decision.Garrison.Update != nil {
		t.Fatal("lossy land domain overrode native non-ground garrison exemption")
	}
	input = ownGoalMovementFixture()
	input.Projection.Units[0].Movement = 0
	planner, err = NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cache := ownGoalGarrisonFixture(input)
	decision, err = planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || !decision.Known || decision.Status != retail.TaskAlreadyMoved || decision.Command != nil || decision.Garrison.Update != nil {
		t.Fatal("exhausted actual movement still deducted a garrison cache")
	}
	decision, err = planner.Plan(context.Background(), "army:stack", "t0", nil)
	if err != nil || !decision.Known || decision.Command != nil || decision.Garrison.Update != nil {
		t.Fatal("same-position order invented a cache update")
	}
}
func TestOwnedGoalMovementRejectsStaleForeignCacheAndOwnsPreparedFacts(t *testing.T) {
	input := ownGoalMovementFixture()
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cache := ownGoalGarrisonFixture(input)
	cache.Revision++
	if _, err := planner.Plan(context.Background(), "army:stack", "t3", cache); err == nil {
		t.Fatal("stale cache frame admitted")
	}
	cache = ownGoalGarrisonFixture(input)
	cache.Identity.GameID++
	if _, err := planner.Plan(context.Background(), "army:stack", "t3", cache); err == nil {
		t.Fatal("foreign private garrison cache admitted")
	}
	cache = ownGoalGarrisonFixture(input)
	input.Projection.Units[0].Health = 1
	input.Projection.Cities[0].OwnerID = "foreign"
	input.Projection.Rules.Units[0].Mobility.Movement = rules.NativeMoveAir
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", cache)
	if err != nil || decision.Garrison.Update == nil || decision.Garrison.Update.State.Strength != 74 {
		t.Fatal("caller mutated prepared own HP/class/movement/city facts")
	}
}
