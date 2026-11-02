package rules

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

var rulesByteCopySink []byte

// Compare on the same machine rather than fixing a brittle absolute latency.
// A defensive scalar-byte copy may allocate/reflect, but cannot walk each byte
// through the generic recursive cloner. The generous ratio tolerates GC noise.
func TestRulesLargeByteCloneStaysWithinBulkCopyBudget(t *testing.T) {
	payload := bytes.Repeat([]byte("canonical-rules"), 1<<16)
	baseline := testing.Benchmark(func(b *testing.B) {
		for range b.N {
			rulesByteCopySink = bytes.Clone(payload)
		}
	})
	cloned := testing.Benchmark(func(b *testing.B) {
		for range b.N {
			rulesByteCopySink = cloneRulesValue(reflect.ValueOf(payload)).Bytes()
		}
	})
	t.Logf("bulk copy %dns/op; rules clone %dns/op", baseline.NsPerOp(), cloned.NsPerOp())
	if cloned.NsPerOp() > 25*baseline.NsPerOp() {
		t.Fatalf("scalar-byte clone exceeds 25x bulk-copy budget: bulk=%dns/op clone=%dns/op", baseline.NsPerOp(), cloned.NsPerOp())
	}
}

func TestRulesScalarSliceCopiesPreserveTypeNilEmptyAndOwnership(t *testing.T) {
	for _, input := range []any{
		[]byte(nil), []byte{}, []byte{1, 2}, json.RawMessage(nil), json.RawMessage{}, json.RawMessage(`{"pin":1}`),
		[]bool{true, false}, []int{1, 2}, []int32{1, 2}, []int64{1, 2}, []uint16{1, 2}, []uint32{1, 2}, []float64{1, 2}, []string{"one", "two"},
	} {
		value := reflect.ValueOf(input)
		cloned := cloneRulesValue(value)
		if cloned.Type() != value.Type() || cloned.IsNil() != value.IsNil() || !reflect.DeepEqual(cloned.Interface(), input) {
			t.Fatalf("copy changed scalar slice type/value/nil: %T", input)
		}
		if value.Len() > 0 {
			original := reflect.New(value.Type().Elem()).Elem()
			original.Set(value.Index(0))
			cloned.Index(0).Set(reflect.Zero(value.Type().Elem()))
			if !reflect.DeepEqual(value.Index(0).Interface(), original.Interface()) {
				t.Fatalf("copy aliases scalar input %T", input)
			}
		}
	}
}
