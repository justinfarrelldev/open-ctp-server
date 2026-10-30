package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Normal observer uncertainty (AI-001) is not malformed input. With actual
// research-body proof, absence of Facts and valid INCOMPLETE Facts must leave
// the same justified source cursor at Selection, not error/discard that proof.
func TestEarlyCadenceIncompleteSelectionBlocksNormallyAndRetainsBodyProgress(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state, _, outcome := runEarlyCadenceBodies(t, state, program, true, engine.CommandSetResearch)
	input := ownedRallyPassInput(t, state)
	absent, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || absent.Known || absent.Command != nil || absent.Work == nil {
		t.Fatalf("absent facts baseline=%+v err=%v", absent, err)
	}
	facts := strategicPolicyFacts()
	facts.MaximumThreat = nil
	facts.Incomplete = true
	bound, err := BindEarlyCadenceFacts(ctx, input, facts)
	if err != nil {
		t.Fatal(err)
	}
	incomplete, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{Facts: &bound, Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || incomplete.Known || incomplete.Command != nil || incomplete.Work == nil {
		t.Fatalf("incomplete observer facts became error or false completed phase: %+v err=%v", incomplete, err)
	}
	if absent.Work.Next.ContentHash != incomplete.Work.Next.ContentHash {
		t.Fatal("unused unknown strategic facts changed justified progress")
	}
	staged := input
	staged.Work = &incomplete.Work.Next
	memory, err := StrategicCheckpointFromWork(ctx, staged)
	if err != nil || memory.Phase != EarlyCadenceSelection || memory.Pending != nil {
		t.Fatal("actual research progress discarded", err)
	}
}
