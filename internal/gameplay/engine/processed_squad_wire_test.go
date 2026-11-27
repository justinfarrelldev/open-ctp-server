package engine

import (
	"encoding/json"
	"testing"
)

func TestProcessedSquadClassWireCandidate(t *testing.T) {
	for _, closed := range []bool{false, true} {
		key := t.Name()
		w := newNativeSourceSchedulerWork("<&>")
		w.LastGoalChanges = &NativeSourceCallbackReference{Actor: key}
		w.Classes = &NativeSourceSquadClassPass{Armies: []NativeSourceArmyClassInput{{ArmyID: "army", TypeIDs: []string{"unit"}}}}
		w.Matching = &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{0, 255})}
		resetWireMemoForTest(&remainderWireSizes)
		if err := w.admitWire(); err != nil {
			t.Fatal(err)
		}
		previous := remainderWireSizes.candidate(key)
		if previous.owned == nil {
			t.Fatal("cold measurement missing")
		}
		pass := cloneNativeSourceSquadClassPass(w.Classes)
		pass.Callback = NativeSourceCallbackReference{Actor: "a<&>\u2028", FrameGeneration: 1000, MatchCycle: 5}
		w.installProcessedSquadClasses(pass, closed)
		candidate := remainderWireSizes.candidate(key)
		rest, limit := w.wireRemainder(maxNativeSchedulerWorkBytes)
		omitSizedReceipts(&rest, limit)
		if candidate.matches((*plainSchedulerWire)(&rest)) != closed {
			t.Fatalf("closed=%v: class writer did not issue the expected candidate", closed)
		}
		if closed {
			for _, checkpoint := range [][]byte{nil, {}, {0, 255}} {
				w.Matching.Checkpoint = freezePassCheckpoint(checkpoint)
				checkProcessedSquadWorkBound(t, w)
			}
			if previous.owned.Classes.Callback == pass.Callback || &candidate.owned.Classes.Armies[0] != &previous.owned.Classes.Armies[0] {
				t.Fatal("modified or re-decoded private history")
			}
			pass.Armies[0].TypeIDs[0] = "\xff<"
			if candidate.matches((*plainSchedulerWire)(&rest)) {
				t.Fatal("changed mutable class inputs admitted")
			}
		}
		checkProcessedSquadWorkBound(t, w)
		if closed {
			pass = cloneNativeSourceSquadClassPass(w.Classes)
			pass.Callback.Actor = "new\xff<&>"
			w.installProcessedSquadClasses(pass, true)
			if got := remainderWireSizes.candidate(key); got.owned != candidate.owned {
				t.Fatal("retained repaired callback bytes as exact escaped input")
			}
			checkProcessedSquadWorkBound(t, w)
		}
	}
}

func checkProcessedSquadWorkBound(t *testing.T, w *NativeSourceSchedulerWork) {
	t.Helper()
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, delta := range []int{-1, 0, 1} {
		ok, err := schedulerWorkFitsWireBound(w, len(raw)+delta)
		if err != nil || ok != (delta >= 0) {
			t.Fatal(delta, ok, err)
		}
	}
}
