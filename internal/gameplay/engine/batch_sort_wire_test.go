package engine

import (
	"bytes"
	"encoding/json"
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

func TestSchedulerSortCheckpointCodecErrors(t *testing.T) {
	// Keep the old []byte decoder as the independent wire oracle.
	type plain struct {
		Callback       NativeSourceCallbackReference `json:"callback"`
		PreviousDigest string                        `json:"previous_digest"`
		Checkpoint     []byte                        `json:"checkpoint"`
		Digest         string                        `json:"digest"`
	}
	good, err := json.Marshal(plain{Checkpoint: []byte{1}})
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
