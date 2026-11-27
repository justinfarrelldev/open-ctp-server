package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// The caller is copying an already-marshaled, bounded work envelope. Exercise
// the same nested transform, including the cold decoder's null-field errors.
func TestOwnedMatchedMoveMatchesWire(t *testing.T) {
	m := &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint(bytes.Repeat([]byte{0, 255, 3}, 64000)), CommandID: "bad\xff\xfe", Steps: []NativeSourceCallbackReference{{Actor: "actor\xff"}}}
	for _, tc := range []struct {
		name   string
		change func(*NativeSourceMatchedMove)
	}{{"populated", func(*NativeSourceMatchedMove) {}}, {"empty", func(m *NativeSourceMatchedMove) {
		m.Steps = []NativeSourceCallbackReference{}
		m.BeforeCheckpoint = freezePassCheckpoint([]byte{})
	}}, {"null bytes", func(m *NativeSourceMatchedMove) { m.BeforeCheckpoint = freezePassCheckpoint(nil) }}, {"null steps", func(m *NativeSourceMatchedMove) { m.Steps = nil }}} {
		t.Run(tc.name, func(t *testing.T) {
			input := *m
			tc.change(&input)
			raw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			var want NativeSourceMatchedMove
			refErr := json.Unmarshal(raw, &want)
			var got *NativeSourceMatchedMove
			n := testing.AllocsPerRun(2, func() {
				v, err := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(&input))
				if refErr != nil {
					if err == nil || err.Error() != refErr.Error() {
						t.Fatalf("%v, want %v", err, refErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				got = v.Interface().(*NativeSourceMatchedMove)
			})
			if refErr != nil {
				return
			}
			if !reflect.DeepEqual(got, &want) {
				t.Fatal("wire copy mismatch")
			}
			if tc.name == "populated" {
				flipPassByte(&got.BeforeCheckpoint, 0)
				got.Steps[0].Actor = "edited"
				if input.BeforeCheckpoint.bytes()[0] != 0 || input.Steps[0].Actor == "edited" {
					t.Fatal("aliased move")
				}
				t.Logf("%.0f allocations", n)
				if n > 100 {
					t.Fatal("re-decoded move")
				}
			}
		})
	}
}
