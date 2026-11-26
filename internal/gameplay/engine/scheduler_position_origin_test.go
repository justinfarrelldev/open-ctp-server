package engine

import "testing"

func TestCapturedRepeatedPositionOrigins(t *testing.T) {
	s := establishedSlotState(t)
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		err := validateNativeSchedulerGoalRows(s, r, nil)
		if want == "" && err != nil || want != "" && (err == nil || err.Error() != want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	}
	check("")
	for i := range s.NativeSourceTurn.Scheduler.Slots {
		g := s.NativeSourceTurn.Scheduler.Slots[i].Goals
		for j := 1; j < len(g); j++ {
			if g[j].TypeID != "GOAL_EXPLORE" || g[j].Created != g[j-1].Created || g[j].TypeID != g[j-1].TypeID {
				continue
			}
			p := &g[j]
			original := *p
			p.X = -1
			check("native source goal outside public world")
			p.TypeIndex++
			check("native source goal lost pinned target definition")
			*p = original
			p.Created.EventSerial = 0
			check("invalid source scheduler goal chronology")
			p.Created.Actor = "another-actor"
			check("native source goal assigned to another source slot")
			*p = original
			p.Sequence = g[j-1].Sequence
			check("invalid native source goal lifetime/size")
			*p = original
			p.TargetCityID = "city"
			check("position goal has city origin")
			*p = original
			p.TargetArmyID = "army"
			p.X = -1
			check(ErrNativeSourceFrameUnavailable.Error())
			*p = original
			check("")
			return
		}
	}
	t.Fatal("expected adjacent goals with the same creator")
}

func BenchmarkCapturedPositionOrigins(b *testing.B) {
	s := capturedBatchState(b)
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		b.Fatal(err)
	}
	var cursors schedulerRowCursors
	if err = scanNativeSourceSchedulerWork(s, r, &cursors); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := validateNativeSchedulerGoalRows(s, r, &cursors); err != nil {
			b.Fatal(err)
		}
	}
}
