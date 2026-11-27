package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Both images are taken at the slot reader, not reconstructed from actor/revision.
func TestCapturedArmyCertificateRenewal(t *testing.T) {
	dir := os.Getenv("CTP_SLOT_ARMY_CAPTURES")
	if dir == "" {
		t.Skip("set rev99 slot army transition capture directory")
	}
	load := func(name string) State {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var s State
		if err = json.Unmarshal(data, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before, next := load("4079-before"), load("4079-next")
	r, err := readOnlyRuntimeForState(next)
	if err != nil {
		t.Fatal(err)
	}
	var c schedulerSlotCertificates
	scan := func(s *State) error {
		read := participantValidationRead{state: s, runtime: r, slotCertificates: &c}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	if err := scan(&before); err != nil || c.world == nil {
		t.Fatalf("capture ingress: %v", err)
	}
	old := c.world
	changed := -1
	other := -1
	for i, a := range next.Armies {
		if !sameSlotValue(a, old.Armies[i]) {
			if changed != -1 {
				t.Fatal("not a single Army change")
			}
			changed = i
		} else if a.NativeBegin != nil {
			other = i
		}
	}
	if changed < 0 || other < 0 || next.Armies[changed].NativeBegin.Entrench == nil || !next.Armies[changed].NativeBegin.Entrench.OrderConsumed || old.Armies[changed].NativeBegin.Entrench.OrderConsumed {
		t.Fatal("not the captured EntrenchOrder consumption")
	}
	if err := scan(&next); err != nil || c.world == old {
		t.Fatalf("changed input not certified: %v", err)
	}
	if c.world.Armies[other].NativeBegin != old.Armies[other].NativeBegin {
		t.Fatal("unchanged Army row refrozen")
	}
	a, b := c.world.Armies[changed], next.Armies[changed]
	if a.NativeBegin == b.NativeBegin || a.NativeBegin == old.Armies[changed].NativeBegin || !sameSlotValue(a, b) || &a.NativeBegin.Entrench.Units[0] == &b.NativeBegin.Entrench.Units[0] {
		t.Fatal("changed child borrowed or stale")
	}
	// A simultaneous Work writer can normalize on copy. Such a slot may not
	// inherit admission, even if the Army copy itself was exact.
	next.Armies[changed].NativeBegin.ExecutedThisTurn = !a.NativeBegin.ExecutedThisTurn
	next.NativeSourceTurn.Scheduler.Slots[31].Work.GoalRemovals = []NativeSourceGoalRemoval{}
	if err := scan(&next); err != nil {
		t.Fatal(err)
	}
	if c.missing&(1<<31) == 0 {
		t.Fatal("normalized slot certified")
	}
	// On another new army input, both slot failures retain source order. A
	// later invalid slot must not hide an earlier error on the changed input.
	next.Armies[changed].NativeBegin.ExecutedThisTurn = a.NativeBegin.ExecutedThisTurn
	slots := next.NativeSourceTurn.Scheduler.Slots
	slots[0].Work.Squads = nil
	slots[31].Work.MatchingHistory = matchingHistory{nil}
	accepted := c.world
	want, got := validateNativeSourceTurn(next, r), scan(&next)
	if want == nil || got == nil || want.Error() != "unsupported/unknown source scheduler work" || got.Error() != want.Error() {
		t.Fatalf("cold: %v; warm: %v", want, got)
	}
	if c.world != accepted {
		t.Fatal("installed a certificate after a refused slot")
	}
}

func TestChangedCertificateArmyRequiresSingleKnownWriter(t *testing.T) {
	row := func(id string) Army {
		return Army{ID: id, OwnerID: "owner", UnitIDs: []string{id + "-unit"}, NativeBegin: &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}
	}
	for _, tc := range []struct {
		name   string
		change func([]Army)
		want   int
	}{
		{"executed", func(a []Army) { a[1].NativeBegin.ExecutedThisTurn = true }, 1},
		{"cleared-orders", func(a []Army) { a[0].NativeOrders = nil }, 0},
		{"unknown-orders", func(a []Army) { a[0].NativeOrders.Version = "unknown" }, -1},
		{"membership", func(a []Army) { a[0].UnitIDs[0] = "replacement" }, -1},
		{"orbital", func(a []Army) { a[0].NativeBegin.InSpace = true }, -1},
		{"two-writers", func(a []Army) { a[0].NativeBegin.ExecutedThisTurn = true; a[1].NativeOrders = nil }, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := []Army{row("a"), row("b")}, []Army{row("a"), row("b")}
			tc.change(b)
			if got := changedCertificateArmy(a, b); got != tc.want {
				t.Fatalf("changed row %d, want %d", got, tc.want)
			}
		})
	}
}
