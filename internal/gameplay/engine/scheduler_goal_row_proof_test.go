package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestClosedSchedulerGoalRowProof(t *testing.T) {
	s, err := copyOwnedStateFields(establishedSlotState(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var cert schedulerSlotCertificates
	closed := func() error {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &cert}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	requireParity := func(diagnostic string) {
		t.Helper()
		want, got := validateNativeSourceTurn(s, r), closed()
		if want == nil || got == nil || want.Error() != got.Error() || diagnostic != "" && want.Error() != diagnostic {
			t.Fatalf("closed %v, cold %v", got, want)
		}
	}
	h := s.NativeSourceTurn
	// Retain a second creation of a foreign city goal in the pending class;
	// the different serial makes its city key distinct from the active goal.
	registry := h.Scheduler
	citySlot := &registry.Slots[2]
	var city NativeSourceGoal
	for _, v := range citySlot.Goals {
		if v.TargetCityID != "" {
			city = v
			break
		}
	}
	if city.TargetCityID == "" || city.Created.Actor == h.Actor {
		t.Fatal("missing foreign city goal")
	}
	queued := city
	queued.Sequence = registry.NextGoalSequence
	registry.NextGoalSequence++
	queued.Created.EventSerial++
	queued.Evaluation = nil
	citySlot.NewGoals = []NativeSourceGoal{queued}
	// A failure after the scheduler is not an originating admission.
	count := h.Events.Consumed
	h.Events.Consumed++
	requireParity("source event frontier lost/duplicated events")
	if cert.goalRows != nil {
		t.Fatal("refused turn certified goal rows")
	}
	h.Events.Consumed = count
	if err := closed(); err != nil || cert.goalRows == nil {
		t.Fatalf("missing closed goal evidence: %v", err)
	}
	proof := cert.goalRows
	if err := closed(); err != nil || cert.goalRows != proof {
		t.Fatalf("did not retain matching evidence: %v", err)
	}
	g := &h.Scheduler.Slots[1].Goals[0]
	if g.Created.Actor == h.Actor {
		t.Fatal("need foreign goal origin")
	}
	read := participantValidationRead{state: &s, runtime: r}
	if !proof.matchesLiveInputs(&read) || read.actors[g.Created.Actor] == nil {
		t.Fatal("hit without validated foreign goal cursor")
	}
	citySlot.NewGoals[0].Created.EventSerial = city.Created.EventSerial
	requireParity("duplicate source city goal origin")
	citySlot.NewGoals[0] = queued
	citySlot.NewGoals[0].Sequence = g.Sequence
	requireParity("invalid native source goal lifetime/size")
	citySlot.NewGoals[0] = queued
	nextSerial, generation := h.Events.NextSerial, h.Generation
	h.Events.NextSerial = g.Created.EventSerial
	read = participantValidationRead{state: &s, runtime: r}
	if proof.matchesLiveInputs(&read) {
		t.Fatal("accepted stale FIFO serial")
	}
	requireParity("")
	h.Events.NextSerial = nextSerial
	h.Generation = g.Created.FrameGeneration - 1
	read = participantValidationRead{state: &s, runtime: r}
	if proof.matchesLiveInputs(&read) {
		t.Fatal("accepted stale generation")
	}
	requireParity("")
	h.Generation = generation
	player, _ := playerByIDValue(s, g.Created.Actor)
	cursor := nationForID(&s, player.NationID).NativeParticipant
	cursor.Invocation = 0
	read = participantValidationRead{state: &s, runtime: r}
	if proof.matchesLiveInputs(&read) {
		t.Fatal("did not validate foreign cursor")
	}
	requireParity("")
}

func TestClosedSchedulerGoalRowProofPendingOrder(t *testing.T) {
	s, r := nativeSourceSettleTargetsFixture(t)
	h := s.NativeSourceTurn
	c := s.Nations[0].NativeParticipant
	h.Events = &NativeSourceEventFrontier{Version: rules.NativeSourceEventsVersion, SelectedActor: c.PlayerID, Consumed: 1, NextSerial: 2, Queue: []NativeSourceEvent{}}
	ordinal, _ := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackSettleTargets)
	g := NativeSourceGoal{Sequence: 1, TypeID: "LAND", Created: NativeSourceCallbackReference{
		Actor: c.PlayerID, EventActor: c.PlayerID, NativeIdentityHash: c.NativeIdentityHash,
		Version: rules.NativeSourceEventsVersion, RulesHash: s.Rules.ContentHash, ProgramHash: r.NativeController.CatalogHash,
		FrameTurn: c.Genesis.Turn, FrameGeneration: h.Generation, FrameStage: NativeSourceStageCallback,
		EventSerial: 1, EventKind: NativeSourceEventBeginTurn, Callback: NativeSourceCallbackSettleTargets,
		CallbackOrdinal: ordinal, ParticipantInvocation: c.Invocation,
	}}
	slot := &h.Scheduler.Slots[1]
	slot.NewGoals = []NativeSourceGoal{g, g}
	slot.NewGoals[1].Sequence = 2
	h.Scheduler.NextGoalSequence = 3
	var cert schedulerSlotCertificates
	scan := func() error {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &cert}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	if err := scan(); err != nil || cert.goalRows == nil {
		t.Fatalf("valid pending rows: %v, certified=%t", err, cert.goalRows != nil)
	}
	// With the same row count, IDs and header, change insertion order, and
	// independently break the later FIFO. Only the row error may be returned.
	slot.NewGoals[0], slot.NewGoals[1] = slot.NewGoals[1], slot.NewGoals[0]
	h.Events.Consumed++
	for _, err := range []error{validateNativeSourceTurn(s, r), scan()} {
		if err == nil || err.Error() != "source pending goals lost insertion order" {
			t.Fatalf("changed pending rows: %v", err)
		}
	}
}
