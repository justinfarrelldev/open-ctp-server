package engine

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestSchedulerWireBoundDoesNotSerializeFrozenMap(t *testing.T) {
	points := make([]nativeHumanSortPoint, 9800)
	for i := range points {
		points[i] = nativeHumanSortPoint{ID: "tile:<&>" + strconv.Itoa(i), X: i % 140, Y: i / 140}
	}
	g, err := ownSortGeometry(points)
	if err != nil {
		t.Fatal(err)
	}
	w := newNativeSourceSchedulerWork()
	provenance := bidInputsFixture(nil, nil).provenance
	provenance.Geometry = g
	w.HumanSort = &NativeSourceHumanSort{Checkpoint: freezePassCheckpoint([]byte{}), Provenance: provenance, PreviousDigest: strings.Repeat("&", 64)}
	w.HumanSortHistory = []*ArchivedHumanSort{mustArchiveSort(t, w.HumanSort), nil}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []int{-1, 0, 1} {
		ok, err := schedulerWorkFitsWireBound(w, len(raw)+d)
		if err != nil || ok != (d >= 0) {
			t.Fatalf("delta %d: %v, %v", d, ok, err)
		}
	}
	b := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if ok, e := schedulerWorkFitsWireBound(w, len(raw)); !ok || e != nil {
				b.Fatal(ok, e)
			}
		}
	})
	if n := b.AllocedBytesPerOp(); n >= int64(len(raw)/4) {
		t.Fatalf("allocated %d B to bound %d B of mostly frozen geometry", n, len(raw))
	}
	if w.HumanSort.Provenance.Geometry.data != g.data {
		t.Fatal("changed source geometry")
	}
}
