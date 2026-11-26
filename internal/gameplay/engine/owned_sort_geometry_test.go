package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestTypedSchedulerWorkSortGeometry(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	p := k.provenance
	p.Geometry = make([]nativeHumanSortPoint, 9800)
	for i := range p.Geometry {
		p.Geometry[i] = nativeHumanSortPoint{ID: "tile", X: i % 140, Y: i / 140}
	}
	for _, id := range []string{"ordinary", "a\xff\xffb"} {
		p.Geometry[3].ID = id
		raw, e := json.Marshal(p)
		if e != nil {
			t.Fatal(e)
		}
		var want NativeSourceHumanSortProvenance
		if e = json.Unmarshal(raw, &want); e != nil {
			t.Fatal(e)
		}
		copy := func() *NativeSourceHumanSortProvenance {
			v, e := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(p))
			if e != nil {
				t.Fatal(e)
			}
			return v.Interface().(*NativeSourceHumanSortProvenance)
		}
		got := copy()
		if !reflect.DeepEqual(got, &want) {
			t.Fatal("wire copy differs", id)
		}
		got.Geometry[3].X++
		if got.Geometry[3].X == p.Geometry[3].X {
			t.Fatal("shared coordinates")
		}
		if id == "ordinary" {
			n := testing.AllocsPerRun(2, func() { _ = copy() })
			t.Logf("%.0f allocations", n)
			if n > 2000 {
				t.Fatalf("parsed each point: %.0f allocations", n)
			}
		}
	}
}
