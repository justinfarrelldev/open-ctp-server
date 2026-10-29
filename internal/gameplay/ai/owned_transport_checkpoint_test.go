package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestOwnedTransportWorkRejectsForeignIdentityAndCorruptComponentInsideValidOuterWork(t *testing.T) {
	input := ownedTransportFixture()
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareOwnedTransportCheckpoint(context.Background(), input, decision.Reservation)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &saved.Next
	foreign := input
	foreign.GameID++
	if _, err := OwnedTransportFromWork(context.Background(), foreign); err == nil {
		t.Fatal("transport component rebound to another game")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(input.Work.Data, &root); err != nil {
		t.Fatal(err)
	}
	var envelope controllerComponentEnvelope
	if err := json.Unmarshal(root[ownedTransportWorkKey], &envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Data[0] = 'x'
	root[ownedTransportWorkKey], err = json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	corrupt, err := engine.NewAIPlayerWork("own", 12, saved.Next.Sequence, raw)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &corrupt
	if _, err := OwnedTransportFromWork(context.Background(), input); err == nil {
		t.Fatal("valid outer work hash concealed corrupt reserved task bytes")
	}
}

func TestOwnedTransportReservationCheckpointsImmutablePlanAndClearsOnlyTerminalMembership(t *testing.T) {
	input := ownedTransportFixture()
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	old, err := engine.NewAIPlayerWork("own", 12, 8, []byte(`{"large":9007199254740993,"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &old
	saved, err := PrepareOwnedTransportCheckpoint(context.Background(), input, decision.Reservation)
	if err != nil || saved.ExpectedSequence != 8 || saved.Next.Sequence != 9 || !bytes.Contains(saved.Next.Data, []byte(`9007199254740993`)) {
		t.Fatal("transport work lost ordinary CAS/other exact fields")
	}
	input.Work = &saved.Next
	restored, err := OwnedTransportFromWork(context.Background(), input)
	if err != nil || restored == nil || !reflect.DeepEqual(restored, decision.Reservation) {
		t.Fatal("immutable native transport reservation changed on private component restart")
	}
	if _, err := PrepareOwnedTransportCheckpoint(context.Background(), input, nil); err == nil {
		t.Fatal("in-progress actual transport refs silently cleared without completion/failure")
	}
	changed := *restored
	changed.Assignments = append([]OwnedTransportAssignment(nil), restored.Assignments...)
	changed.Assignments[0].TransportID = "small-deck"
	if _, err := PrepareOwnedTransportCheckpoint(context.Background(), input, &changed); err == nil {
		t.Fatal("persisted task rebound actual reserved carrier")
	}
	for index, id := range []string{"flex", "small-deck"} {
		input.Projection.Units[index].TransportID = id
		input.Projection.Units[index].TileID = ""
		input.Projection.Units[index].ArmyID = ""
	}
	input.Projection.Revision++
	cleared, err := PrepareOwnedTransportCheckpoint(context.Background(), input, nil)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &cleared.Next
	restored, err = OwnedTransportFromWork(context.Background(), input)
	if err != nil || restored != nil {
		t.Fatal("terminal cargo membership retained stale task refs")
	}
	if _, err := PrepareOwnedTransportCheckpoint(context.Background(), input, decision.Reservation); err == nil {
		t.Fatal("completed transport plan resurrected from an older creation snapshot")
	}
}
