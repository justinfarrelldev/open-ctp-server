package retail

import (
	"context"
	"math"
	"testing"
)

func rallyEligibilityBool(value bool) *bool { return &value }

// CTPGoal::Ok_To_Rally: singleton false before terrain; water goal true; land
// goal permits water armies and armies on its actual known connected landmass.
func TestRallyPermissionRetainsNativeTerrainBranchesAndExplicitUnknownConnectivity(t *testing.T) {
	ctx := context.Background()
	same := RallyDecision{Value: true, Known: true}
	different := RallyDecision{Known: true}
	facts := []RallyTerrainAgent{{Land: rallyEligibilityBool(true), SameContinent: same}, {Land: rallyEligibilityBool(false), SameContinent: different}}
	result, err := AssessRallyPermission(ctx, rallyEligibilityBool(true), facts)
	if err != nil || !result.Known || !result.Value {
		t.Fatal("water army incorrectly blocked rally to same-continent land goal")
	}
	facts[0].SameContinent = different
	result, err = AssessRallyPermission(ctx, rallyEligibilityBool(true), facts)
	if err != nil || !result.Known || result.Value {
		t.Fatal("known land army on different continent permitted rally")
	}
	result, err = AssessRallyPermission(ctx, rallyEligibilityBool(false), facts)
	if err != nil || !result.Known || !result.Value {
		t.Fatal("native water-goal early permission lost")
	}
	result, err = AssessRallyPermission(ctx, nil, facts)
	if err != nil || result.Known {
		t.Fatal("unknown target terrain became land/water default")
	}
	facts[0].SameContinent = RallyDecision{}
	result, err = AssessRallyPermission(ctx, rallyEligibilityBool(true), facts)
	if err != nil || result.Known {
		t.Fatal("different partial observed components were assumed separate continents")
	}
	facts[0].Land = nil
	facts[0].SameContinent = same
	result, err = AssessRallyPermission(ctx, nil, facts)
	if err != nil || !result.Known || !result.Value {
		t.Fatal("independently same continent did not permit unknown land/water branches")
	}
	result, err = AssessRallyPermission(ctx, nil, facts[:1])
	if err != nil || !result.Known || result.Value {
		t.Fatal("one-agent native no-rally guard consumed missing target facts")
	}
}

// Goal_Too_Expensive uses TOTAL attacking UNIT count, not committed army count;
// both boundaries are strict (>12 and value>needed*3).
func TestRallyCostUsesStrictNativeUnitCountAndTripleValue(t *testing.T) {
	needed := float64(100)
	for _, test := range []struct {
		count            int64
		value            float64
		needed           *float64
		known, expensive bool
	}{{12, 99999, nil, true, false}, {13, 300, &needed, true, false}, {13, 301, &needed, true, true}, {13, 301, nil, false, false}} {
		observation := GoalStrengthObservation{}
		if test.needed != nil {
			observation.Known = true
			observation.Strength.Value = *test.needed
		}
		result, err := AssessRallyCost(context.Background(), test.count, test.value, observation)
		if err != nil || result.Known != test.known || result.Value != test.expensive {
			t.Fatalf("strict source rally cost %+v -> %+v %v", test, result, err)
		}
	}
	bad := math.MaxFloat64
	if _, err := AssessRallyCost(context.Background(), 13, 301, GoalStrengthObservation{Strength: Strength{Value: bad}, Known: true}); err == nil {
		t.Fatal("nonfinite needed triple accepted")
	}
	if _, err := AssessRallyCost(context.Background(), -1, 100, GoalStrengthObservation{Strength: Strength{Value: needed}, Known: true}); err == nil {
		t.Fatal("negative current troop count accepted")
	}
}
