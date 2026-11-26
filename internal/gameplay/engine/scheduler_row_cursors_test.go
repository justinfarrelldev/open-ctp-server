package engine

import "testing"

func TestSchedulerRowsReuseOnlyVerifiedSlotCursors(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var cursors schedulerRowCursors
	if err := scanNativeSourceSchedulerWork(s, r, &cursors); err != nil {
		t.Fatal(err)
	}
	actors := 0
	for i, c := range cursors {
		if c == nil {
			continue
		}
		p, ok := playerByIDValue(s, c.PlayerID)
		if !ok || p.NativeIndex == nil || *p.NativeIndex != i {
			t.Fatal("cursor in wrong lane")
		}
		actors++
	}
	if actors < 7 {
		t.Fatalf("only %d verified cursors", actors)
	}
	measure := func(c *schedulerRowCursors) float64 {
		return testing.AllocsPerRun(3, func() {
			if err := validateNativeSchedulerGoalRows(s, r, c); err != nil {
				t.Fatal(err)
			}
		})
	}
	cold, warm := measure(nil), measure(&cursors)
	if warm >= cold {
		t.Fatalf("row scan allocations %.0f vs %.0f", warm, cold)
	}
	t.Logf("row scan %.0f vs %.0f", warm, cold)
	for _, c := range cursors {
		if c != nil {
			c.NativeIdentityHash = "wrong"
			break
		}
	}
	if validateNativeSourceSchedulerState(s, r) == nil {
		t.Fatal("new scan accepted changed cursor")
	}
}
