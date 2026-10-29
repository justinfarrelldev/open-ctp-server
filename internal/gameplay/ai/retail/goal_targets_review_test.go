package retail

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type goalTargetCancelContext struct {
	context.Context
	checks int
}

func (c *goalTargetCancelContext) Err() error {
	c.checks++
	if c.checks > 2 {
		return context.Canceled
	}
	return nil
}
func TestMapGoalTargetAdmissionCancelsInsideSelectedSiteTraversal(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 100, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "city", Types: GoalTargetCity}}}
	for x := 0; x < 100; x++ {
		input.Settlements = append(input.Settlements, SettlementTarget{X: x, Land: true})
	}
	ctx := &goalTargetCancelContext{Context: context.Background()}
	if _, err := GenerateMapGoalTargets(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("bounded target-position admission ignored mid-work cancellation: %v", err)
	}
}
func TestMapGoalTargetCreationKeepsWholeSourcePhaseOrderAndBothMiscContributions(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "mixed", Types: GoalTargetSettleLand | GoalTargetUnexplored | GoalTargetGoodyHut | GoalTargetChokePoint}}, Active: []rules.OriginalAIGoalElement{{GoalID: "mixed", MaxEval: 1}}, Settlements: []SettlementTarget{{X: 0, Y: 0, Land: true}}, Misc: []MapGoalMiscObservation{{X: 0, Y: 0, Choke: true, Hut: true}}}
	result, err := GenerateMapGoalTargets(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want := []MapGoalTarget{{GoalID: "mixed", Kind: MapGoalSettle}, {GoalID: "mixed", Kind: MapGoalExplore}, {GoalID: "mixed", Kind: MapGoalChoke}, {GoalID: "mixed", Kind: MapGoalHut}}
	if !reflect.DeepEqual(result.Targets, want) {
		t.Fatalf("source pending additions incorrectly changed live counts or phase/cell branch order: %+v", result.Targets)
	}
	input.CivilizationZero = true
	result, err = GenerateMapGoalTargets(context.Background(), input)
	if err != nil || len(result.Targets) != 1 || result.Targets[0].Kind != MapGoalSettle {
		t.Fatal("civilization0 exclusion incorrectly removed settlement or retained explore/misc")
	}
}
func TestMapGoalSettlementRoomPreservesSignedTruncationAndRepresentableBoundary(t *testing.T) {
	for _, test := range []struct {
		rate  float64
		count int64
		want  int
	}{{2.9, 1, 1}, {2.9, 2, 0}, {0.9, 0, 0}, {-0.9, 0, 0}, {-1.1, 0, 0}, {float64(math.MaxInt32) + 0.9, 0, 1}} {
		input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "land", Types: GoalTargetSettleLand}}, Active: []rules.OriginalAIGoalElement{{GoalID: "land", MaxEval: test.rate}}, Existing: []MapGoalCount{{GoalID: "land", Count: test.count}}, Settlements: []SettlementTarget{{Land: true}}}
		result, err := GenerateMapGoalTargets(context.Background(), input)
		if err != nil || len(result.Targets) != test.want {
			t.Fatalf("raw source room rate%v count%d=%d %v", test.rate, test.count, len(result.Targets), err)
		}
	}
}

func TestMapGoalTargetMiscTraversalScalesWithObservedFactsNotHiddenMapArea(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 1_000_000, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "hut", Types: GoalTargetGoodyHut}}, Active: []rules.OriginalAIGoalElement{{GoalID: "hut"}}, Misc: []MapGoalMiscObservation{{X: 999999, Hut: true}, {X: 1, Hut: true}}}
	before := append([]MapGoalMiscObservation(nil), input.Misc...)
	result, err := GenerateMapGoalTargets(context.Background(), input)
	if err != nil || len(result.Targets) != 2 || result.Targets[0].X != 1 || result.Targets[1].X != 999999 || result.Work != 7 || !reflect.DeepEqual(before, input.Misc) {
		t.Fatalf("sparse owned-observation target work/order/ownership=%+v %v", result, err)
	}
}

func TestMapGoalTargetCreationRejectsMalformedCountsGeometryPoliciesAndFloats(t *testing.T) {
	for _, input := range []MapGoalGenerationInput{
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 2}},
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Active: []rules.OriginalAIGoalElement{{GoalID: "missing"}}},
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "settle", Types: GoalTargetSettleLand}}, Active: []rules.OriginalAIGoalElement{{GoalID: "settle", MaxEval: math.Inf(1)}}},
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "settle", Types: GoalTargetSettleLand}}, Active: []rules.OriginalAIGoalElement{{GoalID: "settle", MaxEval: float64(math.MaxInt32) + 1}}},
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "settle", Types: GoalTargetSettleLand}}, Existing: []MapGoalCount{{GoalID: "settle", Count: -1}}},
		{Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Misc: []MapGoalMiscObservation{{X: 1, Hut: true}}},
	} {
		if _, err := GenerateMapGoalTargets(context.Background(), input); err == nil {
			t.Fatal("invalid source map goal frame admitted")
		}
	}
}
