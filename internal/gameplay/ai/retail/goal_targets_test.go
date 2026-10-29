package retail

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CtpAi::AddSettleTargets reads raw MaxEval minus current live goal count,
// truncates to sint32, and scans the SAME ordered selected target list for each
// active type. This is not scheduler Limits/per-city MaxEval arithmetic.
func TestSourceMapGoalCreationKeepsSettlementRoomsTypeOrderAndSourceDomains(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 12, Height: 12, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "land", Types: GoalTargetSettleLand}, {ID: "sea", Types: GoalTargetSettleSea}}, Active: []rules.OriginalAIGoalElement{{GoalID: "land", MaxEval: 2.9, PerCity: true}, {GoalID: "sea", MaxEval: 1.9}}, Existing: []MapGoalCount{{GoalID: "land", Count: 1}}, Settlements: []SettlementTarget{{ID: "water", X: 9, Y: 9, Land: false, Value: 90}, {ID: "land-first", X: 2, Y: 2, Land: true, Value: 80, BasedOnMemory: true}, {ID: "land-second", X: 3, Y: 3, Land: true, Value: 70}}}
	result, err := GenerateMapGoalTargets(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want := []MapGoalTarget{{GoalID: "land", Kind: MapGoalSettle, X: 2, Y: 2, BasedOnMemory: true}, {GoalID: "sea", Kind: MapGoalSettle, X: 9, Y: 9}}
	if !reflect.DeepEqual(result.Targets, want) {
		t.Fatalf("source settle target queue=%+v want %+v", result.Targets, want)
	}
}
func TestSourceExploreTargetCreationUsesFiveCellGridAndExistingTypeGate(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 11, Height: 6, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "explore", Types: GoalTargetUnexplored}}, Active: []rules.OriginalAIGoalElement{{GoalID: "explore", MaxEval: 0}}, Explored: []MapGoalPoint{{X: 0, Y: 0}, {X: 5, Y: 5}}}
	result, err := GenerateMapGoalTargets(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want := []MapGoalTarget{{GoalID: "explore", Kind: MapGoalExplore, X: 0, Y: 5}, {GoalID: "explore", Kind: MapGoalExplore, X: 5, Y: 0}, {GoalID: "explore", Kind: MapGoalExplore, X: 10, Y: 0}, {GoalID: "explore", Kind: MapGoalExplore, X: 10, Y: 5}}
	if !reflect.DeepEqual(result.Targets, want) {
		t.Fatalf("native x-outer/y-inner5 exploration=%+v", result.Targets)
	}
	input.Existing = []MapGoalCount{{GoalID: "explore", Count: 1}}
	result, err = GenerateMapGoalTargets(context.Background(), input)
	if err != nil || len(result.Targets) != 0 {
		t.Fatal("existing explore type failed to suppress native regeneration")
	}
	input.Existing = nil
	input.CivilizationZero = true
	result, err = GenerateMapGoalTargets(context.Background(), input)
	if err != nil || len(result.Targets) != 0 {
		t.Fatal("source civilization0 exploration exclusion lost")
	}
}

// AI-031 excludes the original unchecked hut branch for choke-only goals. Facts
// are supplied known actor observations, never a scan of hidden canonical cells.
func TestSourceMiscMapGoalCreationExcludesWrongFamilyAndKeepsSparseCellOrder(t *testing.T) {
	input := MapGoalGenerationInput{Grid: AnalysisGridConfig{Width: 10, Height: 10, Resolution: 1}, Definitions: []MapGoalDefinition{{ID: "choke", Types: GoalTargetChokePoint}, {ID: "hut", Types: GoalTargetGoodyHut}}, Active: []rules.OriginalAIGoalElement{{GoalID: "choke"}, {GoalID: "hut"}}, Misc: []MapGoalMiscObservation{{X: 7, Y: 1, Hut: true}, {X: 2, Y: 5, Choke: true}, {X: 2, Y: 3, Hut: true, BasedOnMemory: true}}}
	result, err := GenerateMapGoalTargets(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want := []MapGoalTarget{{GoalID: "choke", Kind: MapGoalChoke, X: 2, Y: 5}, {GoalID: "hut", Kind: MapGoalHut, X: 2, Y: 3, BasedOnMemory: true}, {GoalID: "hut", Kind: MapGoalHut, X: 7, Y: 1}}
	if !reflect.DeepEqual(result.Targets, want) {
		t.Fatalf("native observed misc queue=%+v want %+v", result.Targets, want)
	}
}
