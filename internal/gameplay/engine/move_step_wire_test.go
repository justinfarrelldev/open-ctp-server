package engine

import (
	"encoding/json"
	"testing"
)

// Compare complete size lookups, not just the bytes passed to json.Marshal.
// The producer steps are prefixes of a real compact PG97 Move record.
func BenchmarkMatchingMoveWirePG97(b *testing.B) {
	s := capturedBatchState(b)
	w := s.NativeSourceTurn.Scheduler.Slots[7].Work
	rest, _ := w.wireRemainder(maxNativeSchedulerWorkBytes)
	p := rest.Matching
	if p == nil || p.Move == nil || len(p.Move.Steps) != 4 {
		b.Fatal("missing complete captured Move")
	}
	var stages [5]NativeSourceMatchingPass
	for i := range stages {
		stages[i] = *p
		move := *p.Move
		move.Steps = move.Steps[:i:i]
		move.Complete = i == 4
		if i < 1 {
			move.ArmySerial = 0
		}
		if i < 2 {
			move.UnitsSerial = 0
		}
		stages[i].Move = &move
	}
	for _, pred := range []bool{false, true} {
		name := "whole"
		if pred {
			name = "append"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				for i := range stages {
					var err error
					if pred {
						_, err = matchingReceiptSize(&stages[i])
					} else {
						_, err = matchingWireSizes.size(p.Digest, &stages[i])
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestMoveStepWireBounds(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	p := &NativeSourceMatchingPass{Digest: "move step bound", Checkpoint: freezePassCheckpoint([]byte{1}), SelectionBounds: &NativeSourcePriorityBounds{Max: 4}, Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte{2}), Steps: []NativeSourceCallbackReference{}, ArmySerial: 9}}
	w.Matching = p
	check := func() {
		t.Helper()
		raw, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range []int{-1, 0} {
			fits, e := schedulerWorkFitsWireBound(w, len(raw)+d)
			if e != nil || fits != (d == 0) {
				t.Fatalf("compact bound %d %+d: %v, %v", len(raw), d, fits, e)
			}
		}
	}
	check()
	old := matchingWireSizes.candidate(p.Digest).owned
	if old == nil || old.SelectionBounds == p.SelectionBounds {
		t.Fatal("no detached predecessor")
	}
	p.Move.ArmySerial = 1000
	p.Move.UnitsSerial = ^uint64(0)
	p.Move.Complete = true // exercise decimal growth and true/false width independently of legality
	p.Move.Steps = append(p.Move.Steps, NativeSourceCallbackReference{Actor: "<&\u2028", EventSerial: 3})
	check()
	appended := matchingWireSizes.candidate(p.Digest).owned
	if appended == old || appended.SelectionBounds != old.SelectionBounds {
		t.Fatal("one Move step recopied the unchanged matching receipt")
	}
	if len(old.Move.Steps) != 0 || old.Move.ArmySerial != 9 {
		t.Fatal("modified previous measurement")
	}
	p.Move.Steps[0].Actor = "replacement"
	p.Move.Steps = append(p.Move.Steps, NativeSourceCallbackReference{})
	check()
	if appended.Move.Steps[0].Actor != "<&\u2028" {
		t.Fatal("size image borrowed mutable step storage")
	}
	p.SelectionBounds.Max = 123456
	p.Move.Steps = append(p.Move.Steps, NativeSourceCallbackReference{})
	check()
	p.Move.UnitsSerial = 0
	p.Move.Complete = false
	p.Move.Steps = append(p.Move.Steps, NativeSourceCallbackReference{Actor: "\xff"})
	check()
	// The invalid byte was escaped as six bytes, not the three-byte UTF-8
	// replacement rune. A repaired lookup must not inherit its wire size.
	p.Move.Steps[len(p.Move.Steps)-1].Actor = "\uFFFD"
	check()
}
