package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestRepeatedCallbackDecodeOwnsExactWire(t *testing.T) {
	ref := NativeSourceCallbackReference{Actor: "one", ProgramHash: strings.Repeat("b", 64)}
	raw, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	var out NativeSourceCallbackReference
	if err := out.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	out.Actor = "changed"
	if n := testing.AllocsPerRun(20, func() {
		if err := out.UnmarshalJSON(raw); err != nil || out != ref {
			t.Fatal("changed scalar", err)
		}
	}); n != 0 {
		t.Fatalf("identical callback allocated %.0f times", n)
	}
	i := bytes.Index(raw, []byte("one"))
	copy(raw[i:], "two")
	if err := out.UnmarshalJSON(raw); err != nil || out.Actor != "two" {
		t.Fatal("mutated raw key", err)
	}
	bad := append(bytes.Clone(raw[:len(raw)-1]), []byte(`,"actor":"two"}`)...)
	old := out
	if err := out.UnmarshalJSON(bad); err == nil || out != old {
		t.Fatal("duplicate admitted after warm decode")
	}
}

func TestCallbackReferenceOnlyImmutableScalars(t *testing.T) {
	r := reflect.TypeFor[NativeSourceCallbackReference]()
	for i := 0; i < r.NumField(); i++ {
		f := r.Field(i)
		switch f.Type.Kind() {
		case reflect.String, reflect.Int, reflect.Int32, reflect.Uint64:
		default:
			t.Fatalf("wire reuse requires ownership review for %s", f.Name)
		}
	}
}
