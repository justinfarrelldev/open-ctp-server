package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedGarrisonSetupFixture() ControllerInput {
	input := ownGoalMovementFixture()
	bonus := float64(5)
	input.Projection.Cities[0].DefenderBonus = &bonus
	input.Projection.Cities[0].Specialists = map[string]int{"POP_SLAVE": 9}
	input.Projection.Cities[0].Population = 10
	return input
}

// ComputeCityGarrisons: minimum=offensive+defensive+ranged; slave floor=count/2;
// needed threat*Defensive.DefenseMatch; current no-order/non-transport armies.
func TestOwnedCityGarrisonProducerUsesActualSourceArmiesSlavesBonusAndObservedThreat(t *testing.T) {
	input := ownedGarrisonSetupFixture()
	policy := &retail.CityGarrisonPolicy{Offensive: 1, Defensive: 1, Ranged: 1, DefenseMatch: 0.5}
	threats := map[string]retail.GarrisonThreatObservation{"city": {Value: 20, Known: true, Estimated: true}}
	frames, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || len(frames) != 1 {
		t.Fatal(err)
	}
	city := frames[0]
	if city.Identity != input.Identity() || city.Revision != input.Projection.Revision || city.Turn != input.Projection.Turn || city.CityID != "city" || !city.Current.Known || city.Current.State != (retail.GarrisonState{Count: 2, Strength: 26}) || city.Current.Estimated || !city.Needed.Known || city.Needed.State != (retail.GarrisonState{Count: 4, Strength: 10}) || !city.Needed.Estimated {
		t.Fatalf("actual own current/needed source cache=%+v", city)
	}
	planner, err := NewOwnedGoalMovementPlanner(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3", &city)
	if err != nil || !decision.Known || decision.Command != nil || decision.Status != retail.TaskFailed {
		t.Fatal("source producer's slave garrison did not gate actual movement task")
	}
	input.Projection.Cities[0].Specialists["POP_SLAVE"] = 0
	*input.Projection.Cities[0].DefenderBonus = 999
	*city.DefenderBonus = 777
	if frames[0].Current.State.Strength != 26 {
		t.Fatal("producer retained mutable world/cache arithmetic")
	}
}
func TestOwnedCityGarrisonProducerSkipsOrdersAndTransportsWithoutGuessingMissingFacts(t *testing.T) {
	input := ownedGarrisonSetupFixture()
	policy := &retail.CityGarrisonPolicy{}
	threats := map[string]retail.GarrisonThreatObservation{"city": {Known: true}}
	input.Projection.MovementOrders = []engine.MovementOrder{{PlayerID: "own", ArmyID: "stack", UnitID: "a", UnitIDs: []string{"a", "b"}, TileID: "t3", CommandID: "prior"}}
	input.Projection.Cities[0].DefenderBonus = nil
	frames, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || !frames[0].Current.Known || frames[0].Current.State != (retail.GarrisonState{}) {
		t.Fatal("army with retained orders counted in source current garrison or empty sum required unavailable bonus")
	}
	input.Projection.MovementOrders = nil
	frames, err = ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || frames[0].Current.Known {
		t.Fatal("missing actual native city bonus inferred from default combat values")
	}
	input = ownedGarrisonSetupFixture()
	input.Projection.Rules.Units[0].TransportCapacity = 1
	input.Projection.Rules.Units[0].Mobility.Carry = rules.NativeCarryMedLand
	input.Projection.Units[1].ArmyID = ""
	input.Projection.Units[1].TransportID = "a"
	input.Projection.Units[1].TileID = ""
	frames, err = ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || !frames[0].Current.Known || frames[0].Current.State.Count != 0 {
		t.Fatal("native positive-capacity transport counted as city garrison")
	}
	frames, err = ObserveOwnedCityGarrisons(context.Background(), input, nil, nil)
	if err != nil || frames[0].Needed.Known {
		t.Fatal("missing active strategy/threat became zero needed defense")
	}
}
