package jsoncopy

import (
	"reflect"
	"testing"
)

type orderedCopyCallback struct {
	Call func() `json:"-"`
}

func (c *orderedCopyCallback) MarshalJSON() ([]byte, error) {
	if c.Call != nil {
		c.Call()
	}
	return []byte(`{}`), nil
}

// An earlier codec may synchronously change later borrowed input. Capturing
// future struct rows before their ordered copy changes this observable result.
func TestStructSliceCodecCallbackPreservesLaterBorrowedRowReadOrder(t *testing.T) {
	type row struct {
		ID       string
		Callback *orderedCopyCallback
	}
	input := []row{{ID: "first", Callback: &orderedCopyCallback{}}, {ID: "before"}}
	calls := 0
	input[0].Callback.Call = func() { calls++; input[1].ID = "after" }
	out, err := ordinary.CopyReflect(reflect.ValueOf(input))
	if err != nil {
		t.Fatal(err)
	}
	got := out.Interface().([]row)
	if calls != 1 || got[0].ID != "first" || got[1].ID != "after" {
		t.Fatal("codec order or later row capture changed", calls, got)
	}
	got[0].ID = "detached"
	if input[0].ID != "first" || got[0].Callback == input[0].Callback || got[0].Callback.Call != nil {
		t.Fatal("callback result retains borrowed input")
	}
}
