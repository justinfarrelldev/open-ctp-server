package ai

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestStrategicCheckpointActualQueuedIntentIsNotBodyOutcomeBeforeOrAfterResolution(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state.Phase.Mode = "simultaneous"
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}
	next, events, result, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	state = earlyCadenceRestart(t, next)
	in = ownedRallyPassInput(t, state)
	if events[0].Type != "command.queued" {
		t.Fatal("fixture was not an actual queued ordinary command")
	}
	if _, err := EarlyCadenceOutcomeFromBody(ctx, in, command, events[0], result); err == nil {
		t.Fatal("actual accepted insertion became false government-body proof")
	}
	for _, actor := range []string{"own", "enemy"} {
		next, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-close-" + actor, ActorPlayerID: actor, Type: engine.CommandRoundComplete}, state.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
		state = earlyCadenceRestart(t, next)
	}
	in = ownedRallyPassInput(t, state)
	if in.Projection.Diplomacy.GovernmentID != "NEXT_G" {
		t.Fatal("fixture did not actually execute the queued body")
	}
	pending, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
	if err != nil || pending.Known || pending.Command != nil || pending.Work != nil {
		t.Fatal("current adopted government/resolution without own body receipt proved past success", pending, err)
	}
	memory, err := StrategicCheckpointFromWork(ctx, in)
	if err != nil || memory.Turn != 76 || memory.Pending == nil {
		t.Fatal("pending source callback did not survive turn/restart", err)
	}
}
func TestStrategicCheckpointBatchPreservesUnrelatedExactDataAndLastCounter(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	raw := []byte(`{"schema":"` + engine.AIControllerVersion + `","unrelated":{"exponent":1e+9,"wide":9007199254740993}}`)
	saved, err := engine.NewAIPlayerWork("own", in.Projection.Turn, math.MaxUint64-1, raw)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &saved
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, batch.Input(), program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, step.Work); err != nil {
		t.Fatal(err)
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if work.ExpectedSequence != math.MaxUint64-1 || work.Next.Sequence != math.MaxUint64 || !strings.Contains(string(work.Next.Data), `9007199254740993`) || !strings.Contains(string(work.Next.Data), `1e+9`) {
		t.Fatal("cadence consumed pure counters/lost unrelated exact root data")
	}
	draft := batch.Input()
	if err := ValidateEarlyCadencePolicy(ctx, draft, program); err != nil {
		t.Fatal(err)
	}
	owned, err := StrategicCheckpointFromWork(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	owned.Pending.Command.Payload[0] = 'x'
	owned.Previous.Composition.Overlays = append(owned.Previous.Composition.Overlays, "changed")
	fresh, err := StrategicCheckpointFromWork(ctx, draft)
	if err != nil || fresh.Pending.Command.Payload[0] != '{' || len(fresh.Previous.Composition.Overlays) != 0 {
		t.Fatal("component output aliases durable memory", err)
	}
	var before, after map[string]json.RawMessage
	json.Unmarshal(raw, &before)
	json.Unmarshal(work.Next.Data, &after)
	if !reflect.DeepEqual(before["unrelated"], after["unrelated"]) {
		t.Fatal("unrelated exact root bytes changed")
	}
}
func TestStrategicCheckpointForeignPrivateStateDoesNotAffectCommandsMemoryOrRNG(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	first, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	calls := state.RetailRNG.Calls
	for i := range state.Nations {
		if state.Nations[i].ID == "enemy" {
			state.Nations[i].Gold = 998877
			state.Nations[i].ResearchTargetID = "A"
			state.Nations[i].Advances = []string{"Z"}
			state.Nations[i].Readiness = "war"
		}
	}
	for i := range state.Units {
		if state.Units[i].OwnerID == "enemy" {
			state.Units[i].Health = 1
			state.Units[i].Movement = 3
		}
	}
	other := ownedRallyPassInput(t, state)
	second, err := PlanEarlyCadence(ctx, other, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) || state.RetailRNG.Calls != calls {
		t.Fatal("foreign private changes influenced early strategy/work/command/RNG")
	}
}
