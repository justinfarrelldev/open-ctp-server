package retail

import (
	"context"
	"strings"
	"testing"
)

func rallyPassIdentity() ScheduleIdentity {
	return ScheduleIdentity{GameID: 41, PlayerID: "own", Turn: 12, RulesVersion: "ctp2-supported-v2", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 1}
}
func rallyPassFrame() RallyPassFrame {
	mp := int64(300)
	partial := RallyDecision{Known: true}
	return RallyPassFrame{Identity: rallyPassIdentity(), Revision: 1, Permission: RallyDecision{Value: true, Known: true}, TooExpensive: RallyDecision{Known: true}, Agents: []RallyAgent{{ID: "A", Units: 1, Position: RallyPosition{Known: true}, PositionFilled: partial, MinimumMovement: &mp}, {ID: "B", Units: 1, Position: RallyPosition{X: 2, Known: true}, PositionFilled: partial, MinimumMovement: &mp}, {ID: "C", Units: 1, Position: RallyPosition{X: 6, Known: true}, PositionFilled: partial, MinimumMovement: &mp}}}
}
func newTestRallyPass(t *testing.T, f RallyPassFrame) *RallyPass {
	t.Helper()
	pass, err := NewRallyPass(context.Background(), f.Identity, "goal-task", AnalysisGridConfig{Width: 20, Height: 1, Resolution: 1}, f)
	if err != nil {
		t.Fatal(err)
	}
	return pass
}
func TestRallyPassPreservesTemporaryPartnerPromotionAndHistoricalCursor(t *testing.T) {
	// RallyTroops: A chooses B, promotes B before A, then advances A's iterator
	// to C. It must NOT execute B as another primary or restart matching at front.
	f := rallyPassFrame()
	pass := newTestRallyPass(t, f)
	pass, step, err := pass.Next(context.Background(), f)
	if err != nil || step.Action == nil || step.Action.Kind != RallyMovePrimary || step.Action.ActorID != "A" || step.Action.OtherID != "B" {
		t.Fatalf("first source pair %+v/%v", step, err)
	}
	// Body succeeds but has not reached the destination; legitimate reciprocal
	// uses the CURRENT A position after authoritative body observation.
	f.Revision++
	f.Agents[0].Position.X = 1
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil || step.Action == nil || step.Action.Kind != RallyMoveCounter || step.Action.ActorID != "B" || step.Action.Destination.X != 1 {
		t.Fatalf("current reciprocal target %+v/%v", step, err)
	}
	f.Revision++
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil || step.Action == nil || step.Action.ActorID != "C" {
		t.Fatalf("temporary-list promotion repeated/skipped wrong source primary %+v/%v", step, err)
	}
	cp := pass.Checkpoint()
	if len(cp.Order) != 3 || cp.Order[0] != "B" || cp.Order[1] != "A" || cp.Order[2] != "C" {
		t.Fatalf("source temporary list lost %+v", cp.Order)
	}
}
func TestRallyPassDoesNotUndoActualColocationWithObsoleteReciprocal(t *testing.T) {
	f := rallyPassFrame()
	f.Agents = f.Agents[:2]
	pass := newTestRallyPass(t, f)
	pass, step, err := pass.Next(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	move := *step.Action
	f.Revision++
	f.Agents[0].Position = f.Agents[1].Position
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: move.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil || step.Action == nil || step.Action.Kind != RallyGroup || step.Action.ActorID != "A" || step.Action.OtherID != "B" {
		t.Fatalf("AI-041 obsolete reciprocal instead of actual grouping %+v/%v", step, err)
	}
	f.Revision++
	f.Agents[0].Units = 2
	f.Agents[1].Dead = true
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	_, step, err = pass.Next(context.Background(), f)
	if err != nil || !step.Done || !step.ReadyForGoal || step.Action != nil {
		t.Fatalf("actual merged completion did not stop rally %+v/%v", step, err)
	}
}
func TestRallyPassSkipsAlreadyCompleteFullCellsAndIrrelevantGates(t *testing.T) {
	f := rallyPassFrame()
	f.Agents = f.Agents[:2]
	f.Agents[0].Position.X = 0
	f.Agents[1].Position.X = 1
	for i := range f.Agents {
		f.Agents[i].Units = 12
		f.Agents[i].PositionFilled = RallyDecision{Value: true, Known: true}
	}
	f.Permission = RallyDecision{}
	f.TooExpensive = RallyDecision{Known: true}
	_, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
	if err != nil || !step.Done || !step.ReadyForGoal || step.Action != nil {
		t.Fatal("AI-041 complete full cells forced unnecessary move", err)
	}
}
func TestRallyPassExactSkipDoesNotInheritIrrelevantEstimatedCompleteness(t *testing.T) {
	f := rallyPassFrame()
	f.Agents = f.Agents[:2]
	f.Agents[1].Position.X = 1
	for i := range f.Agents {
		f.Agents[i].PositionFilled = RallyDecision{Value: true, Known: true, Estimated: true}
	}
	f.Permission = RallyDecision{Known: true}
	_, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
	if err != nil || !step.ReadyForGoal || step.Estimated {
		t.Fatal("independent exact no-rally permission tainted by irrelevant estimated completion")
	}
}
func TestRallyPassExhaustionAndThreeColocatedHistoricalGroups(t *testing.T) {
	f := rallyPassFrame()
	zero := int64(0)
	for i := range f.Agents {
		f.Agents[i].MinimumMovement = &zero
	}
	pass := newTestRallyPass(t, f)
	for count := 0; count < 2; count++ {
		next, step, err := pass.Next(context.Background(), f)
		if err != nil || step.Action == nil || step.Action.Kind != RallyMovePrimary {
			t.Fatal("source already-moved pass yielded wrong action", err)
		}
		pass, err = next.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
		if err != nil {
			t.Fatal(err)
		}
	}
	pass, step, err := pass.Next(context.Background(), f)
	if err != nil || !step.Done || step.ReadyForGoal || step.Status != TaskInProgress || pass.Checkpoint().Cursor != 3 {
		t.Fatal("exhausted incomplete rally became goal-ready", err)
	}
	f = rallyPassFrame()
	for i := range f.Agents {
		f.Agents[i].Position.X = 0
	}
	pass = newTestRallyPass(t, f)
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil || step.Action.Kind != RallyGroup || step.Action.ActorID != "A" || step.Action.OtherID != "B" {
		t.Fatal("first colocated source pair wrong")
	}
	f.Revision++
	f.Agents[0].Units = 2
	f.Agents[1].Dead = true
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil || step.Action == nil || step.Action.Kind != RallyGroup || step.Action.ActorID != "C" || step.Action.OtherID != "A" {
		t.Fatal("source dead-slot skip/historical next group was not C absorbing A", err)
	}
	f.Revision++
	f.Agents[2].Units = 3
	f.Agents[0].Dead = true
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	_, step, err = pass.Next(context.Background(), f)
	if err != nil || !step.ReadyForGoal {
		t.Fatal("actual final historical source group not complete")
	}
}
func TestRallyPassKnownSkipFailureAndUnavailableDoNotDefaultToSuccess(t *testing.T) {
	f := rallyPassFrame()
	f.Permission = RallyDecision{}
	f.TooExpensive = RallyDecision{}
	_, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
	if err != nil || step.Known || step.Done || step.Action != nil {
		t.Fatal("unknown rally gates fabricated permission/failure")
	}
	f.Permission = RallyDecision{Known: true}
	f.TooExpensive = RallyDecision{Known: true}
	_, step, err = newTestRallyPass(t, f).Next(context.Background(), f)
	if err != nil || !step.Done || !step.ReadyForGoal {
		t.Fatal("known not-permitted gate did not skip rally after passed expense")
	}
	f = rallyPassFrame()
	pass := newTestRallyPass(t, f)
	pass, step, err = pass.Next(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: false})
	if err != nil {
		t.Fatal(err)
	}
	_, step, err = pass.Next(context.Background(), f)
	if err != nil || !step.Done || step.Status != TaskFailed || step.ReadyForGoal {
		t.Fatal("failed native GotoGoal/transport body became goal-ready")
	}
}
