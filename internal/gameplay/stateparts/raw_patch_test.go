package stateparts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestRawPatchDoesNotExpandUnchangedCells(t *testing.T) {
	var cells strings.Builder
	for n := 0; n < 256; n++ {
		if n > 0 {
			cells.WriteByte(',')
		}
		fmt.Fprintf(&cells, `{"id":"t%d","terrain":"plain"}`, n)
	}
	base := []byte(`{"tiles":[` + cells.String() + `],"revision":1,"units":[{"id":"u"}]}`)
	next := []byte(`{"units":[],"revision":2,"tiles":[` + cells.String() + `]}`)
	a, _ := Split(base)
	b, _ := Split(next)
	expected := Diff(a, b)
	run := func() {
		p, e := DiffRaw(base, next)
		if e != nil || !reflect.DeepEqual(p, expected) {
			t.Fatal("different patch", p, e)
		}
	}
	if n := testing.AllocsPerRun(10, run); n > 135 {
		t.Fatalf("unchanged tile section expanded: %.0f allocations", n)
	}
}

func TestSparseEditInsideTileSection(t *testing.T) {
	var items []string
	for i := 0; i < 9800; i++ {
		items = append(items, fmt.Sprintf(`{"id":"tile-%d","env":{"cost":3}}`, i))
	}
	doc := func() []byte { return []byte(`{"tiles":[` + strings.Join(items, ",") + `]}`) }
	base := doc()
	items[44] = `{"env":{"cost":4},"id":"tile-44"}`
	next := doc()
	a, _ := Split(base)
	b, _ := Split(next)
	want := Diff(a, b)
	n := testing.AllocsPerRun(2, func() {
		got, err := DiffRaw(base, next)
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Fatal(got, err)
		}
	})
	t.Logf("%.0f allocations", n)
	if n > 500 {
		t.Fatalf("expanded unchanged terrain: %.0f allocations", n)
	}
}

func TestSparseEditWithAmbiguousMember(t *testing.T) {
	for _, items := range []string{`{"id":"same"},{"id":"s\\u0061me"}`, `{"id":"other","\\u0069d":"same"},{"id":"same"}`, `{"id":"same"},{"nested":{"id":"same"}}`, `null,{"id":"same"}`, `{"id":"同"},{"id":"同"}`} {
		a := []byte(`{"tiles":[` + items + `]}`)
		b := []byte(strings.Replace(string(a), `"}`, `","changed":true}`, 1))
		x, _ := Split(a)
		y, _ := Split(b)
		got, e := DiffRaw(a, b)
		if e != nil || !reflect.DeepEqual(got, Diff(x, y)) {
			t.Fatal(items, got, e)
		}
	}
}

func FuzzSparseArrayPatch(f *testing.F) {
	for _, v := range []string{`{"id":"same"}`, `{"id":"s\\u0061me"}`, `{"id":"a","id":"same"}`, `{"ID":"same"}`, `{"id":"界"}`, `null`, `0`} {
		f.Add(v, `{"id":"same","owner":"new"}`)
	}
	f.Fuzz(func(t *testing.T, s, v string) {
		if len(s)+len(v) > 8192 {
			return
		}
		wrap := func(a string) []byte { return []byte(`{"tiles":[` + s + `,` + a + `,{"id":"last"}]}`) }
		old, next := wrap(`{"id":"same"}`), wrap(v)
		a, e := Split(old)
		if e != nil {
			return
		}
		b, e := Split(next)
		if e != nil {
			return
		}
		got, e := DiffRaw(old, next)
		if e != nil || !reflect.DeepEqual(got, Diff(a, b)) {
			t.Fatal("patch diverged", got, e)
		}
	})
}

func TestRawPatchMatchesCompleteDiff(t *testing.T) {
	inputs := []string{`{}`, `{"x":null,"tiles":[{"id":"a"},{"id":"a"}],"units":null}`, `{"tiles": [{"x":0,"id":"b"},null],"x":1}`, `{"tiles":[{"id":"b","x":0},null],"z":9223372036854775807}`}
	for _, a := range inputs {
		for _, b := range inputs {
			x, _ := Split([]byte(a))
			y, _ := Split([]byte(b))
			p, e := DiffRaw([]byte(a), []byte(b))
			if e != nil || !reflect.DeepEqual(p, Diff(x, y)) {
				t.Fatalf("wrong delta %s -> %s: %v %v", a, b, p, e)
			}
		}
	}
	for _, bad := range []string{"null", "[]", "[", "{\"tiles\":[}"} {
		if _, e := DiffRaw([]byte(bad), []byte(bad)); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
