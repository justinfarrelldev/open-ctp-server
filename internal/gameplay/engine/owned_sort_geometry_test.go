package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOwnedArchivedGoalListMatchesCodec(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	p := k.provenance
	p.Geometry = []nativeHumanSortPoint{{ID: "a"}}
	for i := 0; i < 256; i++ {
		x := int64(i)
		p.Goals = append(p.Goals, NativeSourceGoal{TypeID: "bad\xff", Evaluation: &NativeSourceGoalEvaluation{RawPriority: &x}})
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var want NativeSourceHumanSortProvenance
	if err = json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	var got *NativeSourceHumanSortProvenance
	n := testing.AllocsPerRun(2, func() {
		v, e := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(p))
		if e != nil {
			t.Fatal(e)
		}
		got = v.Interface().(*NativeSourceHumanSortProvenance)
	})
	if !reflect.DeepEqual(got, &want) {
		t.Fatal("wire repair differs")
	}
	*got.Goals[2].Evaluation.RawPriority = 300
	if *p.Goals[2].Evaluation.RawPriority != 2 {
		t.Fatal("shared evaluation")
	}
	t.Logf("%.0f allocations", n)
	if n > 6000 {
		t.Fatal("decoded ordinary goal rows")
	}
}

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
