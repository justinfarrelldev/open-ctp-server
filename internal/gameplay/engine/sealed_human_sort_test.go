package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestArchivedHumanSortDetachedReplacement(t *testing.T) {
	index, river := 2, false
	provenance := bidInputsFixture(&index, &river).provenance
	provenance.Advances = []string{"<&>"}
	h := &NativeSourceHumanSort{Provenance: provenance, Checkpoint: freezePassCheckpoint([]byte("kernel")), Digest: "one"}
	a, err := ArchiveNativeSourceHumanSort(h)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(h)
	h.Digest = "source"
	river = true
	read, err := a.Read()
	if err != nil {
		t.Fatal(err)
	}
	if *read.Provenance.Explored[0].River {
		t.Fatal("source fog mutated archive")
	}
	read.Provenance.Advances[0] = "read"
	read.Digest = "replacement"
	b, err := ArchiveNativeSourceHumanSort(read)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(a)
	if len(want) != a.wire.escapedSize || !bytes.Equal(got, want) {
		t.Fatal("returned copy mutated sealed Sort")
	}
	if b.wire == a.wire {
		t.Fatal("replacement inherited provenance")
	}
	var restored ArchivedHumanSort
	if err := json.Unmarshal(got, &restored); err != nil || restored.wire == a.wire {
		t.Fatal("SQL restore inherited admission", err)
	}
}
func mustArchiveSort(t *testing.T, h *NativeSourceHumanSort) *ArchivedHumanSort {
	t.Helper()
	a, err := ArchiveNativeSourceHumanSort(h)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestArchivedHumanSortWriterProjection(t *testing.T) {
	p := bidInputsFixture(nil, nil).provenance
	p.Goals = []NativeSourceGoal{{Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}}}
	h := &NativeSourceHumanSort{Provenance: p, Checkpoint: freezePassCheckpoint([]byte{})}
	a := mustArchiveSort(t, h)
	w := newNativeSourceSchedulerWork()
	w.HumanSortHistory = []*ArchivedHumanSort{a}
	writer := cloneNativeSourceSchedulerWork(w)
	want, err := json.Marshal(cloneNativeSourceHumanSort(h))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(writer.HumanSortHistory[0])
	raw, _ := json.Marshal(a)
	if bytes.Equal(raw, want) || !bytes.Equal(want, got) {
		t.Fatal("writer must materialize nil Explore overlays, not change raw archive")
	}
	if cloneNativeSourceSchedulerWork(writer).HumanSortHistory[0].wire != writer.HumanSortHistory[0].wire {
		t.Fatal("repeat writer lost fixed image")
	}
	var restored ArchivedHumanSort
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	x, err := restored.Read()
	if err != nil || x.Provenance.Goals[0].Evaluation.Explore.Strategy.Overlays != nil {
		t.Fatal("restore normalized historical overlays", err)
	}
}

func TestArchivedHumanSortNonDecodableWriterStaysCold(t *testing.T) {
	p := bidInputsFixture(nil, nil).provenance
	p.Armies = []nativeHumanSortArmy{{UnitIDs: []string{}}}
	h := &NativeSourceHumanSort{Provenance: p, Checkpoint: freezePassCheckpoint([]byte{})}
	a := mustArchiveSort(t, h)
	w := newNativeSourceSchedulerWork()
	w.HumanSortHistory = []*ArchivedHumanSort{a}
	writer := cloneNativeSourceSchedulerWork(w)
	read, err := writer.HumanSortHistory[0].Read()
	if err != nil || read.Provenance.Armies[0].UnitIDs != nil {
		t.Fatal("typed writer is readable even when the codec would reject it", err)
	}
	turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
	turn.Scheduler.Slots[0].Work = writer
	if _, err := copyOwnedSourceTurnFields(turn); err == nil {
		t.Fatal("copier admitted normalized null unit_ids")
	}
}
