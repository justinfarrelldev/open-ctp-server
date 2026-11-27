package engine

import (
	"math"
	"testing"
)

func TestSlotRefreshOwnsChangedArmyChild(t *testing.T) {
	s, r := nativeSourceSettleTargetsFixture(t)
	order := &NativeSourceEntrench{Serial: 1, Units: []NativeSourceEntrenchUnit{{ID: "unit", Serial: 2}}}
	s.Armies = []Army{
		{ID: "other", NativeBegin: &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}},
		{ID: "changed", NativeBegin: &NativeArmyBeginFlags{Version: nativeArmyBeginVersion, Entrench: order}},
	}
	var c schedulerSlotCertificates
	if !c.refresh(slotValidationInputs(s), r) {
		t.Fatal("initial refresh declined")
	}
	old := c.world
	child := &s.Armies[1].NativeBegin.Entrench.Units[0]
	child.Consumed = true
	if !c.refresh(slotValidationInputs(s), r) {
		t.Fatal("changed refresh declined")
	}
	child.Serial++
	before, after := old.Armies[1].NativeBegin.Entrench.Units[0], c.world.Armies[1].NativeBegin.Entrench.Units[0]
	if before.Consumed || !after.Consumed || before.Serial != 2 || after.Serial != 2 {
		t.Fatalf("private Army children after live mutation: old %+v renewed %+v", before, after)
	}
	if c.world.Armies[0].NativeBegin != old.Armies[0].NativeBegin {
		t.Fatal("unchanged Army refrozen")
	}
}

func TestSlotRefreshArmyAndSparseAccountProof(t *testing.T) {
	s, err := copyOwnedStateFields(establishedSlotState(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var c schedulerSlotCertificates
	closed := func() error {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &c}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	// Seed real evidence, including a dirty bit for Work normalized by the codec.
	s.NativeSourceTurn.Scheduler.Slots[31].Work.GoalRemovals = []NativeSourceGoalRemoval{}
	if err := closed(); err != nil || c.goalRows == nil || c.missing&(1<<31) == 0 {
		t.Fatalf("seed certificate: %v, proof=%t mask=%x", err, c.goalRows != nil, c.missing)
	}
	old := c
	executed, gold := s.Armies[0].NativeBegin.ExecutedThisTurn, s.Nations[0].Gold
	s.Armies[0].NativeBegin.ExecutedThisTurn = !executed
	s.Nations[0].Gold++
	last := len(s.Cities) - 1
	happiness := s.Cities[last].NativeEconomy.Happiness
	s.Cities[last].NativeEconomy.Happiness = math.NaN()
	if c.refresh(slotValidationInputs(s), r) || c != old {
		t.Fatal("late invalid city changed certificate, mask or goal proof")
	}
	if c.world.Armies[0].NativeBegin.ExecutedThisTurn != executed || c.world.Nations[0].Gold != gold || c.world.Cities[last].NativeEconomy.Happiness != happiness {
		t.Fatal("late invalid city partially rewrote the previous image")
	}
	s.Cities[last].NativeEconomy.Happiness = happiness
	// The slot scan can now renew its image, but the later FIFO check must
	// still refuse this turn before a new goal proof can be captured.
	s.NativeSourceTurn.Events.Consumed++
	want, got := validateNativeSourceTurn(s, r), closed()
	if want == nil || got == nil || want.Error() != "source event frontier lost/duplicated events" || got.Error() != want.Error() {
		t.Fatalf("cold: %v; closed: %v", want, got)
	}
	if c.world == old.world || c.world.Nations[0].Gold != s.Nations[0].Gold || c.world.Armies[0].NativeBegin.ExecutedThisTurn != s.Armies[0].NativeBegin.ExecutedThisTurn {
		t.Fatal("slot renewal lost a changed Army or account")
	}
	if c.world.Nations[1].NativeParticipant != old.world.Nations[1].NativeParticipant || c.world.Armies[1].NativeBegin != old.world.Armies[1].NativeBegin {
		t.Fatal("unchanged account or Army refrozen")
	}
	if c.goalRows != nil {
		t.Fatal("post-scheduler refusal certified new goal rows")
	}
}
