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
