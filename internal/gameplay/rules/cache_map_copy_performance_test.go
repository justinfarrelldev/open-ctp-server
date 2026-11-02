package rules

import (
	"fmt"
	"reflect"
	"testing"
)

func TestRulesScalarMapCloneAvoidsPerEntryReflectionTemporaries(t *testing.T) {
	source := map[string]float64{}
	for n := 0; n < 1024; n++ {
		source[fmt.Sprintf("source-field-%d", n)] = float64(n)
	}
	var copied map[string]float64
	allocations := testing.AllocsPerRun(10, func() { copied = cloneRulesValue(reflect.ValueOf(source)).Interface().(map[string]float64) })
	if allocations > 20 {
		t.Fatalf("scalar map clone allocated %.0f objects >20 budget", allocations)
	}
	copied["source-field-0"] = -1
	if source["source-field-0"] != 0 || len(copied) != 1024 {
		t.Fatal("scalar map storage was borrowed")
	}
	type namedKey string
	named := map[namedKey]int64{"key": 7}
	out := cloneRulesValue(reflect.ValueOf(named)).Interface().(map[namedKey]int64)
	out["key"] = 9
	if named["key"] != 7 {
		t.Fatal("named map key/type lost ownership")
	}
}
