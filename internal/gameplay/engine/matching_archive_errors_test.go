package engine

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestBatchSlotWireMatchingArchiveErrors(t *testing.T) {
	row := &NativeSourceMatchingPass{RuinFollowup: &NativeSourceRuinFollowup{}}
	row.RuinFollowup.Strength.Strength.Attack = math.NaN()
	_, old := json.Marshal([]*NativeSourceMatchingPass{row})
	if _, ok := old.(*json.UnsupportedValueError); !ok {
		t.Fatal(old)
	}
	for _, tc := range []struct {
		name string
		h    *ArchivedMatchingPass
	}{{"null", nil}, {"empty", &ArchivedMatchingPass{}}, {"NaN", archiveMatchingWriter(row)}} {
		t.Run(tc.name, func(t *testing.T) {
			turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
			slot := &turn.Scheduler.Slots[0]
			slot.Work.MatchingHistory = matchingHistory{tc.h}
			_, direct := json.Marshal(slot)
			want := direct
			if tc.name == "NaN" {
				wrapped, ok := direct.(*json.MarshalerError)
				if !ok || wrapped.Err.Error() != old.Error() {
					t.Fatal(direct)
				}
				want = old
			}
			if tc.name == "empty" && direct == nil {
				t.Fatal("invalid handle accepted")
			}
			for _, j := range []*batchPassWireJournal{nil, newBatchPassWireJournal(nil)} {
				_, err := batchSlotWire(slot, j)
				checkMatchingArchiveError(t, err, want)
			}
			for _, actor := range []string{"", "actor"} {
				_, err := marshalCanonicalState(State{NativeSourceTurn: turn}, actor)
				checkMatchingArchiveError(t, err, want)
			}
		})
	}
}
func checkMatchingArchiveError(t *testing.T, got, want error) {
	t.Helper()
	if reflect.TypeOf(got) != reflect.TypeOf(want) || want != nil && got.Error() != want.Error() {
		t.Fatalf("got %T %v, want %T %v", got, got, want, want)
	}
}
