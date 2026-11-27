package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

func TestBatchSortWireTracksActualCheckpointReplacement(t *testing.T) {
	b := bytes.Repeat([]byte{1}, 4096)
	s := NativeSourceMatchSort{Checkpoint: freezeSortCheckpoint(b)}
	j := &batchPassWireJournal{publication: &participantPublication{}}
	encode := func(s *NativeSourceMatchSort) *stateparts.SlotSort {
		t.Helper()
		raw, err := j.sortField(s)
		if err != nil || raw == nil {
			t.Fatal(err)
		}
		return raw
	}
	old := encode(&s)
	b[0]++
	if s.Checkpoint.value().raw[0] != 1 {
		t.Fatal("checkpoint retained mutable input")
	}
	next := cloneNativeSourceMatchSort(&s)
	if raw := encode(next); raw != old {
		t.Fatal("recopied unchanged receipt")
	}
	next.Checkpoint = freezeSortCheckpoint(b)
	if encode(next) == old {
		t.Fatal("stale receipt after checkpoint replacement")
	}
	next.Checkpoint = s.Checkpoint
	next.Callback.Actor = "changed"
	if encode(next) == old {
		t.Fatal("stale receipt after header change")
	}
}

func TestCapturedSortFieldSurvivesParticipantPublication(t *testing.T) {
	state := capturedBatchState(t)
	var seq BatchSnapshotSequence
	first, err := seq.prepare(state, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.sorts) == 0 {
		t.Fatal("missing scheduler Sort receipts")
	}
	_, pub, err := first.PublicationWorld()
	if err != nil || pub == nil {
		t.Fatal(err)
	}
	base := pub.Frontier()
	input, err := base.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	next, err := seq.prepare(input, &participantPublication{base: base})
	if err != nil {
		t.Fatal(err)
	}
	for key, field := range first.sorts {
		if next.sorts[key] != field {
			t.Fatal("normalized read or publication lost Sort writer")
		}
	}
	cold, err := seq.Prepare(input)
	if err != nil || len(cold.sorts) != 0 {
		t.Fatal("borrowed snapshot accepted writer", err)
	}
	hot, err := next.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want, err := cold.CanonicalJSON()
	if err != nil || !bytes.Equal(hot, want) {
		t.Fatal("cold wire differs", err)
	}
}

type plainSortReceipt struct {
	Callback       NativeSourceCallbackReference `json:"callback"`
	PreviousDigest string                        `json:"previous_digest"`
	Checkpoint     []byte                        `json:"checkpoint"`
	Digest         string                        `json:"digest"`
}

func TestSchedulerSortCheckpointCodecErrors(t *testing.T) {
	// Keep the old []byte decoder as the independent wire oracle.
	// encoding/json includes the concrete type name in malformed-byte errors.
	type plain plainSortReceipt
	good, err := json.Marshal(plainSortReceipt{Checkpoint: []byte{1}})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{}`, `"??"`, `null`, `[300]`} {
		raw := bytes.Replace(good, []byte(`"AQ=="`), []byte(bad), 1)
		var old plain
		var next NativeSourceMatchSort
		want := decodeNativeGenesisObject(raw, &old)
		got := next.UnmarshalJSON(raw)
		if got == nil || want == nil || got.Error() != want.Error() {
			t.Fatalf("%s: %v != %v", bad, got, want)
		}
	}
}

func TestEqualDecodedSortReceiptsHaveDistinctWriters(t *testing.T) {
	raw, err := json.Marshal(plainSortReceipt{Checkpoint: bytes.Repeat([]byte{1}, 4096)})
	if err != nil {
		t.Fatal(err)
	}
	var a, b NativeSourceMatchSort
	for _, s := range []*NativeSourceMatchSort{&a, &b} {
		if err := json.Unmarshal(raw, s); err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(s)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("wire changed: %v", err)
		}
	}
	turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
	turn.Scheduler.Slots[0].Work.Sort = &a
	owned, err := copyJSONValue(reflect.ValueOf(turn))
	if err != nil {
		t.Fatal(err)
	}
	j := &batchPassWireJournal{publication: &participantPublication{}}
	field := func(s *NativeSourceMatchSort) *stateparts.SlotSort {
		t.Helper()
		f, err := j.sortField(s)
		if err != nil || f == nil {
			t.Fatal("no Sort field", err)
		}
		return f
	}
	first := field(&a)
	if field(&b) == first {
		t.Fatal("fresh decode reused first writer")
	}
	if field(owned.Interface().(*NativeSourceTurnState).Scheduler.Slots[0].Work.Sort) != first {
		t.Fatal("owned read lost first writer")
	}
}

func TestSortCheckpointByteOracle(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{{"nil", nil}, {"empty", []byte{}}, {"nonempty", []byte{0, 255}}} {
		t.Run(tc.name, func(t *testing.T) {
			old := plainSortReceipt{Checkpoint: tc.data}
			want, err := json.Marshal(old)
			if err != nil {
				t.Fatal(err)
			}
			var s NativeSourceMatchSort
			input := bytes.Clone(tc.data)
			s.ReplaceCheckpoint(input)
			if len(input) > 0 {
				input[0]++
				s.CheckpointBytes()[0]++
			}
			got, err := json.Marshal(s)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("marshal: %s != %s (%v)", got, want, err)
			}
			var decoded NativeSourceMatchSort
			var legacy plainSortReceipt
			oracle := decodeNativeGenesisObject(want, &legacy)
			err = json.Unmarshal(want, &decoded)
			if (oracle != nil) != (tc.data == nil) {
				t.Fatalf("legacy null requirement changed: %v", oracle)
			}
			if (err == nil) != (oracle == nil) || (err != nil && err.Error() != oracle.Error()) {
				t.Fatalf("strict receipt: %v vs %v", err, oracle)
			}
			if !reflect.DeepEqual(decoded.CheckpointBytes(), legacy.Checkpoint) {
				t.Fatal("strict receipt bytes differ from slice decoder")
			}
			if !reflect.DeepEqual(cloneNativeSourceMatchSort(&s).CheckpointBytes(), append([]byte(nil), tc.data...)) {
				t.Fatal("storage clone differs from slice clone")
			}
			turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
			turn.Scheduler.Slots[0].Work.Sort = &s
			v, err := copyJSONValue(reflect.ValueOf(turn))
			if oracle != nil {
				if err == nil || err.Error() != oracle.Error() {
					t.Fatalf("owned null: %v vs %v", err, oracle)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(v.Interface().(*NativeSourceTurnState).Scheduler.Slots[0].Work.Sort.CheckpointBytes(), legacy.Checkpoint) {
				t.Fatal("owned copy differs from strict decode")
			}
		})
	}
}

func TestCapturedIndependentSortPublicationBranches(t *testing.T) {
	first, err := new(BatchSnapshotSequence).prepare(capturedBatchState(t), &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	_, pub, err := first.PublicationWorld()
	if err != nil || pub == nil {
		t.Fatal("no typed publication", err)
	}
	base := pub.Frontier()
	var key NativeSourceMatchSort
	index := -1
	for i, s := range base.state.NativeSourceTurn.Scheduler.Slots {
		if s.Work != nil && s.Work.Sort != nil && base.sorts[*s.Work.Sort] != nil {
			index = i
			key = *s.Work.Sort
			break
		}
	}
	if index < 0 {
		t.Fatal("no accepted receipt in capture")
	}
	original := key.CheckpointBytes()
	field := base.sorts[key]
	read := func(t *testing.T, snap *BatchStateSnapshot) State {
		t.Helper()
		s, err := snap.ReadOwned()
		if err != nil {
			t.Fatal(err)
		}
		if got := s.NativeSourceTurn.Scheduler.Slots[index].Work.Sort.CheckpointBytes(); !bytes.Equal(original, got) {
			t.Fatal("owned branch changed published bytes")
		}
		return s
	}
	var retained *BatchStateSnapshot
	t.Run("concurrent", func(t *testing.T) {
		for _, name := range []string{"replace", "retain", "reader"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				input := read(t, base)
				if name == "reader" {
					read(t, base)
					return
				}
				receipt := input.NativeSourceTurn.Scheduler.Slots[index].Work.Sort
				// Replacing with equal bytes keeps the receipt valid for preparation.
				if name == "replace" {
					receipt.ReplaceCheckpoint(original)
				}
				branch, err := new(BatchSnapshotSequence).prepare(input, &participantPublication{base: base})
				if err != nil {
					t.Fatal(err)
				}
				got := branch.sorts[*receipt]
				if got == nil || (got == field) != (name == "retain") {
					t.Fatal("wrong branch writer")
				}
				if name == "replace" {
					receipt.ReplaceCheckpoint([]byte("local edit"))
				} else {
					retained = branch
				}
				read(t, branch)
			})
		}
	})
	read(t, retained)
	read(t, base)
}
