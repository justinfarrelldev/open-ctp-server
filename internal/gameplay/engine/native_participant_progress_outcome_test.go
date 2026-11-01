package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeParticipantProgressQueuedCountryIntentIsNotCompletedBody(t *testing.T) {
	state := nativeProgressFixture(t)
	state.Phase.Mode = "hybrid"
	command := nativeProgressCommand(t, state)
	sources := fixtureSources()
	sources.PrepareNativeParticipantProgress = func(_ State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		return NewNativeParticipantProgressAdmission(request, []NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseGovernment})
	}
	next, events, _, err := Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := OwnNativeParticipantCursor(next, "robot")
	if err != nil || len(events) != 1 || events[0].Type != "command.queued" || cursor.Phase != NativeParticipantPhasePublicWorks || cursor.Pending == nil || cursor.Pending.CommandID != command.ID || cursor.Pending.Sequence != 1 || cursor.Pending.Revision != 1 || cursor.Pending.WorkSequence != 1 || *nationForID(&next, "nation-robot").PublicWorksPercent != 20 {
		t.Fatal("queued acceptance falsely completed actual country body", cursor, events, err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	command = nativeProgressCommand(t, loaded)
	if _, _, _, err := Apply(loaded, command, loaded.Rules, sources); err == nil {
		t.Fatal("accepted queued country token repeated without actual outcome history")
	}
	cursor.Pending.Payload[0] = '['
	canonical, _ := CanonicalStateJSON(loaded)
	if !bytes.Equal(raw, canonical) {
		t.Fatal("owned pending body aliased canonical queued authority")
	}
}
func TestNativeParticipantProgressHumanManualAndLegacyCommandsDoNotRunRobotChoice(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	state, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman, Gender: rules.NativeGenderFemale})
	if err != nil {
		t.Fatal(err)
	}
	sources := fixtureSources()
	sources.PrepareNativeParticipantProgress = func(State, NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		t.Fatal("human command forced through robot source choice")
		return nil, nil
	}
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "manual", ActorPlayerID: "human", Type: CommandSetPublicWorksRate, Payload: json.RawMessage(`{"public_works_percent":7}`)}, state.Rules, sources)
	if err != nil || *nationForID(&next, "nation-human").PublicWorksPercent != 7 {
		t.Fatal("ordinary human manual policy changed", err)
	}
	cursor, err := OwnNativeParticipantCursor(next, "human")
	if err != nil || cursor.Phase != NativeParticipantPhaseBegin {
		t.Fatal("manual command invented source callback progress", cursor, err)
	}
	legacy := fixtureState()
	if _, _, _, err := Apply(legacy, Command{SchemaVersion: CommandSchemaV1, ID: "old", ActorPlayerID: legacy.Phase.ActivePlayerOrder[0], Type: CommandNoop}, legacy.Rules, sources); err != nil {
		t.Fatal("legacy callback omission migrated", err)
	}
}
func TestNativeParticipantProgressOptionalPendingCodecKeepsClosedAdmission(t *testing.T) {
	state := nativeProgressFixture(t)
	cursor, _ := OwnNativeParticipantCursor(state, "robot")
	raw, _ := json.Marshal(cursor)
	for _, tail := range []string{`,"pending":null}`, `,"pending":{}}`, `,"pending":{},"pending":{}}`, `,"unknown":1}`} {
		forged := append(append([]byte{}, raw[:len(raw)-1]...), []byte(tail)...)
		var decoded NativeParticipantCursor
		if err := json.Unmarshal(forged, &decoded); err == nil {
			t.Fatal("malformed optional source field admitted", string(forged))
		}
	}
}
