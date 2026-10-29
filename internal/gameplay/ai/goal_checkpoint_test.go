package ai

import (
	"bytes"
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestGoalMemoryCheckpointUsesNormalWorkCASAndPreservesExactOtherComponentFields(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	old, err := engine.NewAIPlayerWork("own", 12, 8, []byte(`{"large":9007199254740993,"phase":"scheduler","schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &old
	transition, err := PrepareGoalMemoryCheckpoint(context.Background(), input, queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	if transition.ExpectedSequence != 8 || transition.ExpectedHash != old.ContentHash || transition.Next.Sequence != 9 || !bytes.Contains(transition.Next.Data, []byte(`9007199254740993`)) || !bytes.Contains(transition.Next.Data, []byte(`"phase":"scheduler"`)) {
		t.Fatal("goal checkpoint lost ordinary CAS/other exact work fields")
	}
	input.Work = &transition.Next
	loaded, err := GoalMemoryFromWork(context.Background(), input, policies)
	if err != nil || loaded == nil || !reflect.DeepEqual(*loaded, queued) {
		t.Fatal("goal component source queue did not survive root opaque-byte restart")
	}
}
func TestGoalMemoryCheckpointCannotRewindSequenceRebindTargetsOrResurrectDiscardedIDs(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}, {GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergePendingGoals(context.Background(), input, queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareGoalMemoryCheckpoint(context.Background(), input, merged, policies)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &saved.Next
	rewind := merged
	rewind.LastSequence = 1
	if _, err := PrepareGoalMemoryCheckpoint(context.Background(), input, rewind, policies); err == nil {
		t.Fatal("source goal creation counter rewound behind discarded pending ID")
	}
	rebound := cloneGoalMemory(merged)
	rebound.Live[0].Target.X = 3
	if _, err := PrepareGoalMemoryCheckpoint(context.Background(), input, rebound, policies); err == nil {
		t.Fatal("existing portable goal identity rebound to a different target")
	}
	resurrect := cloneGoalMemory(merged)
	extra := resurrect.Live[0]
	extra.ID = "retail-goal-2"
	extra.Sequence = 2
	extra.Target.X = 3
	resurrect.Live = append(resurrect.Live, extra)
	if _, err := PrepareGoalMemoryCheckpoint(context.Background(), input, resurrect, policies); err == nil {
		t.Fatal("discarded goal ID was resurrected rather than consuming a fresh source sequence")
	}
}
