package jsoncopy

import (
	"reflect"
	"testing"
)

type typedLeaf struct{ Text string }

func TestTypedTransformPreparesExactModelDispatchWithoutUniversalCallback(t *testing.T) {
	calls := 0
	typ := reflect.TypeOf(typedLeaf{})
	types := map[reflect.Type]Transform{typ: func(v reflect.Value) (reflect.Value, bool, error) {
		calls++
		x := v.Interface().(typedLeaf)
		x.Text = "changed"
		return reflect.ValueOf(x), true, nil
	}}
	c, err := NewTyped(nil, types)
	if err != nil {
		t.Fatal(err)
	}
	delete(types, typ)
	if c.transform != nil {
		t.Fatal("typed model transform still dispatches a callback for every unrelated scalar")
	}
	input := struct {
		ID     string
		Number float64
		Leaf   typedLeaf
		List   []string
	}{"ordinary", 1.25, typedLeaf{"original"}, []string{"x", "y"}}
	got, err := c.CopyReflect(reflect.ValueOf(input))
	if err != nil || calls != 1 {
		t.Fatal("exact owned type transform was not applied once", calls, err)
	}
	out := got.Interface().(struct {
		ID     string
		Number float64
		Leaf   typedLeaf
		List   []string
	})
	if out.Leaf.Text != "changed" || out.ID != "ordinary" || out.Number != 1.25 {
		t.Fatal("typed transformation changed unrelated leaves", out)
	}
	out.List[0] = "owned"
	if input.List[0] != "x" {
		t.Fatal("typed dispatch lost ownership")
	}
	for _, bad := range []reflect.Type{nil, reflect.TypeOf(""), reflect.TypeOf([]int{})} {
		if _, err := NewTyped(nil, map[reflect.Type]Transform{bad: func(reflect.Value) (reflect.Value, bool, error) { return reflect.Value{}, false, nil }}); err == nil {
			t.Fatal("unsupported transform scope accepted", bad)
		}
	}
}
