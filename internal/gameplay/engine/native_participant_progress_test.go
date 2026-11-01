package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeProgressFixture(t *testing.T) State {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	var err error
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "robot", NationID: "nation-robot", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerAI, Gender: rules.NativeGenderFemale})
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func nativeProgressCommand(t *testing.T, state State) Command {
	t.Helper()
	old, exists := findAIPlayerWork(state.AIControl, "robot")
	sequence := uint64(1)
	hash := ""
	if exists {
		sequence = old.Sequence + 1
		hash = old.ContentHash
	}
	work, err := NewAIPlayerWork("robot", state.Phase.Turn, sequence, []byte(`{"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	return Command{SchemaVersion: CommandSchemaV1, ID: "source-country", IdempotencyKey: "source-country", ActorPlayerID: "robot", Type: CommandSetPublicWorksRate, Payload: json.RawMessage(`{"public_works_percent":58}`), AI: &AIWorkTransition{ExpectedSequence: sequence - 1, ExpectedHash: hash, Next: work}}
}

// CtpAi::BeginTurn country chronology is government -> PW -> science ->
// research, BEFORE MapAnalysis and new retained selection. This tests engine
// transaction authority, not an independent oracle for the trusted choice.
func TestNativeParticipantProgressActualBodyAdvancesCanonicalCursorAndRestarts(t *testing.T) {
	state := nativeProgressFixture(t)
	command := nativeProgressCommand(t, state)
	before, _ := CanonicalStateJSON(state)
	sources := fixtureSources()
	calls := 0
	sources.PrepareNativeParticipantProgress = func(_ State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		calls++
		if request.Cursor.Phase != NativeParticipantPhaseBegin || request.OldWork != nil || request.ProposedWork == nil || request.Revision != 0 || request.Sequence != 0 {
			t.Fatal("factory did not receive actual old frontier")
		}
		return NewNativeParticipantProgressAdmission(request, []NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseGovernment})
	}
	next, _, _, err := Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := OwnNativeParticipantCursor(next, "robot")
	if err != nil || cursor.Phase != NativeParticipantPhaseScience || *nationForID(&next, "nation-robot").PublicWorksPercent != 58 || calls != 1 {
		t.Fatal("accepted actual PW did not finish only PW", cursor, err, calls)
	}
	unchanged, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, unchanged) {
		t.Fatal("progress mutated original authority")
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := CanonicalStateJSON(loaded)
	if !bytes.Equal(raw, again) {
		t.Fatal("canonical progression changed on restart")
	}
}
func TestNativeParticipantProgressRejectsMissingFactoryBeforeSourcesAndStaleWorkBeforeFactory(t *testing.T) {
	state := nativeProgressFixture(t)
	command := nativeProgressCommand(t, state)
	if _, _, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil {
		t.Fatal("selected native source command executed without trusted source factory")
	}
	calls := 0
	sources := fixtureSources()
	sources.PrepareNativeParticipantProgress = func(_ State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		calls++
		return NewNativeParticipantProgressAdmission(request, nil)
	}
	command.AI.ExpectedSequence = 7
	if _, _, _, err := Apply(state, command, state.Rules, sources); err == nil || calls != 0 {
		t.Fatal("native callback ran before original work CAS", err, calls)
	}
}
func TestNativeParticipantProgressClosedRequestAndPhaseSequence(t *testing.T) {
	for _, kind := range []string{"frontier", "cursor", "payload", "phase-gap", "pass", "foreign-admission"} {
		t.Run(kind, func(t *testing.T) {
			state := nativeProgressFixture(t)
			command := nativeProgressCommand(t, state)
			sources := fixtureSources()
			sources.PrepareNativeParticipantProgress = func(_ State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
				steps := []NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseGovernment}
				switch kind {
				case "frontier":
					request.Revision++
				case "cursor":
					request.Cursor.CurrentStrategy.Base = "forged"
				case "payload":
					request.Command.Payload[0] = '['
				case "phase-gap":
					steps = []NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseResearch}
				case "pass":
					request.Command.Type = CommandPass
				case "foreign-admission":
					return &NativeParticipantProgressAdmission{}, nil
				}
				return NewNativeParticipantProgressAdmission(request, steps)
			}
			before, _ := CanonicalStateJSON(state)
			if _, _, _, err := Apply(state, command, state.Rules, sources); err == nil {
				t.Fatal("forged native source progress admitted")
			}
			after, _ := CanonicalStateJSON(state)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected callback modified original state")
			}
		})
	}
}
func TestNativeParticipantProgressMechanicalRejectionCommitsNeitherCursorNorWork(t *testing.T) {
	state := nativeProgressFixture(t)
	command := nativeProgressCommand(t, state)
	command.Payload = json.RawMessage(`{"public_works_percent":101}`)
	sources := fixtureSources()
	sources.PrepareNativeParticipantProgress = func(_ State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		return NewNativeParticipantProgressAdmission(request, []NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseGovernment})
	}
	before, _ := CanonicalStateJSON(state)
	if _, _, _, err := Apply(state, command, state.Rules, sources); err == nil {
		t.Fatal("invalid ordinary body accepted")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("failed body committed source cursor/work/RNG")
	}
}
