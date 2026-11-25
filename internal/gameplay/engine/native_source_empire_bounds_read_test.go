package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestAdmittedEmpireBoundsReadOnlyReturnsKnownOwnerSlot(t *testing.T) {
	actor := 2
	s := State{Players: []Player{{ID: "owner", NativeIndex: &actor}}, NativeSourceTurn: &NativeSourceTurnState{EmpireBounds: newNativeSourceEmpireBounds()}}
	r := &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion}
	if _, ok, err := readAdmittedEmpireBounds(s, "owner", r); err != nil || !ok {
		t.Fatal("known initial owner bounds", err)
	}
	s.NativeSourceTurn.EmpireBounds.Slots[actor].Known = false
	if _, ok, err := readAdmittedEmpireBounds(s, "owner", r); err != nil || ok {
		t.Fatal("unknown owner bound replaced by another slot", err)
	}
	s.NativeSourceTurn.EmpireBounds.Slots = nil
	if _, _, err := readAdmittedEmpireBounds(s, "owner", r); err == nil {
		t.Fatal("malformed slots accepted")
	}
}
