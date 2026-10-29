package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestGoalMemoryRejectsDuplicateLiveSettlementTargets(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergePendingGoals(context.Background(), input, queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := merged.Live[0]
	duplicate.Sequence = 2
	duplicate.ID = "retail-goal-2"
	merged.LastSequence = 2
	merged.Live = append(merged.Live, duplicate)
	if _, _, err := EncodeGoalMemory(merged, policies); err == nil {
		t.Fatal("forged live duplicate settlement target survived native merge invariant admission")
	}
}
func TestGoalMemoryMergeUsesNativeTypeListsAndRetainsWithinTypeOrder(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, []retail.MapGoalTarget{{GoalID: "explore", Kind: retail.MapGoalExplore, X: 5, Y: 0}, {GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}, {GoalID: "explore", Kind: retail.MapGoalExplore, X: 0, Y: 5}})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergePendingGoals(context.Background(), input, queued, policies)
	if err != nil || len(merged.Live) != 3 || merged.Live[0].Sequence != 2 || merged.Live[1].Sequence != 1 || merged.Live[2].Sequence != 3 {
		t.Fatalf("separate source type lists collapsed into global creation order: %+v %v", merged, err)
	}
	next, err := QueueMapGoals(context.Background(), input, merged, policies, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2, BasedOnMemory: true}})
	if err != nil {
		t.Fatal(err)
	}
	next, err = MergePendingGoals(context.Background(), input, next, policies)
	if err != nil || len(next.Live) != 3 || next.LastSequence != 4 || next.Live[0].Target.BasedOnMemory {
		t.Fatal("existing native target equality incorrectly included new memory label or reclaimed creation ID")
	}
}

func TestGoalMemoryIdentityGeometrySequenceAndCodecAdmission(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	targets := []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2, BasedOnMemory: true}}
	for _, change := range []func(*ControllerInput){func(i *ControllerInput) { i.GameID++ }, func(i *ControllerInput) { i.Projection.ViewerPlayerID = "foreign" }, func(i *ControllerInput) { i.CatalogHash = i.RulesHash }, func(i *ControllerInput) { world := *i.Projection.World; world.MinX = 1; i.Projection.World = &world }, func(i *ControllerInput) { i.Projection.Revision = 0 }} {
		bad := input
		change(&bad)
		if _, err := QueueMapGoals(context.Background(), bad, memory, policies, targets); err == nil {
			t.Fatal("goal memory rebound to another context/frontier")
		}
	}
	exhausted := memory
	exhausted.LastSequence = math.MaxUint64
	if _, err := QueueMapGoals(context.Background(), input, exhausted, policies, targets); err == nil {
		t.Fatal("source goal sequence wrapped")
	}
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, targets)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := EncodeGoalMemory(queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded["unknown"] = true
	bad, _ := json.Marshal(decoded)
	digest := sha256.Sum256(bad)
	if _, err := DecodeGoalMemory(context.Background(), bad, hex.EncodeToString(digest[:]), input.Identity(), policies); err == nil {
		t.Fatal("unknown goal memory field admitted despite valid digest")
	}
	if len(memory.Pending) != 0 || !reflect.DeepEqual(targets, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2, BasedOnMemory: true}}) {
		t.Fatal("goal transition mutated input/previous memory")
	}
	if _, err := DecodeGoalMemory(context.Background(), raw, hash, input.Identity(), nil); err == nil {
		t.Fatal("goal memory loaded without pinned definitions")
	}
}
