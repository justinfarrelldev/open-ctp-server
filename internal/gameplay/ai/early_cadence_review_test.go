package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func earlyCadencePendingFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram, engine.Command, engine.Event, engine.Result) {
	t.Helper()
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil || step.Command == nil {
		t.Fatal(step, err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}
	next, events, result, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	return earlyCadenceRestart(t, next), program, command, events[0], result
}
func rawEarlyCadenceCheckpoint(t *testing.T, in ControllerInput, memory *StrategicCheckpoint) ControllerInput {
	t.Helper()
	root, err := controllerWorkRoot(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(memory)
	sum := sha256.Sum256(raw)
	work, err := prepareControllerComponentWork(in, root, strategicCheckpointWorkKey, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	out := in
	out.Work = &work.Next
	return out
}
func TestEarlyCadenceRawDraftCannotSkipReplacePendingRebindOrForgeBody(t *testing.T) {
	ctx := context.Background()
	state, program, _, _, _ := earlyCadencePendingFixture(t)
	in := ownedRallyPassInput(t, state)
	for _, kind := range []string{"phase", "clear-pending", "replace-token", "previous-overlay", "base", "constructor", "clock", "outcome-without-pending", "done"} {
		t.Run(kind, func(t *testing.T) {
			memory, err := StrategicCheckpointFromWork(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "phase":
				memory.Phase = EarlyCadenceScience
			case "clear-pending":
				memory.Pending = nil
			case "replace-token":
				memory.Pending.CommandID = "substitute"
			case "previous-overlay":
				memory.Previous.Composition.Overlays = []string{"STRATEGY_DEFENSE_NONE"}
				memory.Current = memory.Previous
			case "base":
				memory.Previous.Composition.Base = "STRATEGY_BARBARIAN"
			case "constructor":
				memory.Constructor.PersonalityID = "ZERO"
			case "clock":
				memory.Turn--
			case "outcome-without-pending":
				memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: EarlyCadenceGovernment, Revision: in.Projection.Revision, Sequence: in.EventSequence})
				memory.Pending = nil
				memory.Phase = EarlyCadencePublicWorks
			case "done":
				memory.Phase = EarlyCadenceDone
			}
			candidate := rawEarlyCadenceCheckpoint(t, in, memory)
			if err := ValidateEarlyCadenceDraft(ctx, in, candidate); err == nil {
				t.Fatal("raw checksum laundered source chronology", kind)
			}
		})
	}
	if err := ValidateEarlyCadencePolicy(ctx, in, program); err != nil {
		t.Fatal(err)
	}
}
func TestEarlyCadenceExactBodyOutcomeRejectsQueueForeignSubstitutionAndDuplicates(t *testing.T) {
	ctx := context.Background()
	state, program, command, event, result := earlyCadencePendingFixture(t)
	in := ownedRallyPassInput(t, state)
	for _, kind := range []string{"queued", "foreign-event", "foreign-command", "token", "payload", "sequence", "revision", "result-token"} {
		t.Run(kind, func(t *testing.T) {
			c, e, r := command, event, result
			switch kind {
			case "queued":
				e.Type = "command.queued"
			case "foreign-event":
				e.ActorPlayerID = "enemy"
			case "foreign-command":
				c.ActorPlayerID = "enemy"
			case "token":
				e.CommandID = "different"
			case "payload":
				e.Payload = []byte(`{"government_id":"FISCAL_G"}`)
			case "sequence":
				e.Sequence++
			case "revision":
				r.Revision--
			case "result-token":
				r.CommandID = "other"
			}
			if _, err := EarlyCadenceOutcomeFromBody(ctx, in, c, e, r); err == nil {
				t.Fatal("not actual body accepted", kind)
			}
		})
	}
	outcome, err := EarlyCadenceOutcomeFromBody(ctx, in, command, event, result)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{outcome, outcome}}); err == nil {
		t.Fatal("duplicate body outcome accepted")
	}
	outcome.Body.Payload[0] = 'x'
	if _, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{outcome}}); err == nil {
		t.Fatal("mutated proof accepted")
	}
	memory, _ := StrategicCheckpointFromWork(ctx, in)
	if memory.Pending.Command.Payload[0] != '{' {
		t.Fatal("outcome owns no bytes")
	}
}
func TestEarlyCadenceLegacyMissingFactsCancellationAndPinOwnership(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	legacy, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
	if err != nil || legacy.Command != nil || legacy.Work != nil || legacy.Known {
		t.Fatal("legacy acquired constructor/policy", legacy, err)
	}
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"foreign-game", "foreign-actor", "future-revision", "future-sequence", "future-turn", "personality"} {
		t.Run(kind, func(t *testing.T) {
			c := constructor
			switch kind {
			case "foreign-game":
				c.Identity.GameID++
			case "foreign-actor":
				c.Identity.PlayerID = "enemy"
			case "future-revision":
				c.Revision++
			case "future-sequence":
				c.Sequence++
			case "future-turn":
				c.Turn++
			case "personality":
				c.Personality.Barbarian = true
			}
			if _, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c}); err == nil {
				t.Fatal("unbound constructor accepted")
			}
		})
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := PlanEarlyCadence(cancelCtx, in, program, EarlyCadenceRequest{Constructor: &constructor}); err == nil {
		t.Fatal("canceled source work accepted")
	}
	facts := strategicPolicyFacts()
	facts.ViewerID = "enemy"
	if _, err := BindEarlyCadenceFacts(ctx, in, facts); err == nil {
		t.Fatal("foreign facts accepted")
	}
	facts = strategicPolicyFacts()
	facts.Round++
	if _, err := BindEarlyCadenceFacts(ctx, in, facts); err == nil {
		t.Fatal("wrong source round accepted")
	}
}
func TestEarlyCadenceRootPolicyClosureRequiresPinnedSemanticValidation(t *testing.T) {
	ctx := context.Background()
	state, program, _, _, _ := earlyCadencePendingFixture(t)
	in := ownedRallyPassInput(t, state)
	memory, err := StrategicCheckpointFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	memory.PreviousPolicy.PublicWorks = &zero
	memory.CurrentPolicy.PublicWorks = &zero
	candidate := rawEarlyCadenceCheckpoint(t, in, memory)
	if err := ValidateEarlyCadencePolicy(ctx, candidate, program); err == nil {
		t.Fatal("raw source coefficient substitution survived mandatory program validator")
	}
	if _, err := PlanEarlyCadence(ctx, candidate, program, EarlyCadenceRequest{}); err == nil {
		t.Fatal("planner skipped program validation on pending work")
	}
}
func TestEarlyCadenceSourceBodyFailureRequiresPositiveExactRejectionAndNeverAbsence(t *testing.T) {
	ctx := context.Background()
	state, program, _, _, _ := earlyCadencePendingFixture(t)
	in := ownedRallyPassInput(t, state)
	memory, _ := StrategicCheckpointFromWork(ctx, in)
	notice := engine.Notification{ID: "order-rejected:" + strings.Repeat("a", 64), PlayerID: "own", Kind: "order.rejected", Turn: in.Projection.Turn, CommandID: memory.Pending.CommandID}
	// Supplied source contract fixture, NOT a claim this ordinary government body
	// actually failed. Actual immediate mechanical rollback is in the main test.
	entry := RejectionHistoryEntry{Revision: in.Projection.Revision, Sequence: in.EventSequence, Observation: engine.AIRejectionObservation{PlayerID: "own", CommandType: engine.CommandSetGovernment, Notification: notice}}
	rejected, err := EarlyCadenceOutcomeFromRejection(ctx, in, entry)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{rejected}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("source failed government did not continue PW without claiming adoption", step, err)
	}
	changed := in
	changed.Work = &step.Work.Next
	saved, err := StrategicCheckpointFromWork(ctx, changed)
	if err != nil || saved.Completed[0].Outcome.Rejection == nil {
		t.Fatal("positive failure proof not retained", err)
	}
	if saved.Previous.Composition.Base != memory.Previous.Composition.Base || !reflect.DeepEqual(saved.Current, memory.Current) {
		t.Fatal("failure invented new strategy")
	}
	entry.Observation.CommandType = engine.CommandSetResearch
	if _, err := EarlyCadenceOutcomeFromRejection(ctx, in, entry); err == nil {
		t.Fatal("rejection type substitution accepted")
	}
}
func TestEarlyCadenceTokensMustNotAliasCallerRequestOrHistoricalTurns(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(step.CommandID, "early-cadence:") {
		t.Fatal("caller can alias a future callback to an old service receipt")
	}
}
