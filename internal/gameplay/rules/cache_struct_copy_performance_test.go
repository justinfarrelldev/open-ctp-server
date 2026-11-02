package rules

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRulesCloneReferenceStructSliceAvoidsPerRowTemporaryAllocation(t *testing.T) {
	const count = 1024
	rows := make([]NativeEconomyAsset, count)
	for n := range rows {
		rows[n] = NativeEconomyAsset{ID: "WONDER", RawFields: json.RawMessage(`[{"key":"IncreaseRegard","values":["17"]}]`), ObsoleteBy: []string{"ADVANCE_X"}}
	}
	value := reflect.ValueOf(rows)
	var copy []NativeEconomyAsset
	allocations := testing.AllocsPerRun(5, func() { copy = cloneRulesValue(value).Interface().([]NativeEconomyAsset) })
	// Each row owns two slice headers/backing arrays. No extra reflected row
	// allocation is needed: bulk-copy scalar fields, then repair references.
	if allocations > float64(count*4+16) {
		t.Fatalf("reference struct clone allocates per-row temporary: %.0f > %d", allocations, count*4+16)
	}
	copy[0].RawFields[0] = 'x'
	copy[1].ObsoleteBy[0] = "POISON"
	if rows[0].RawFields[0] != '[' || rows[1].ObsoleteBy[0] != "ADVANCE_X" {
		t.Fatal("bulk struct clone aliased reference field")
	}
	if !reflect.DeepEqual(rows[2], copy[2]) {
		t.Fatal("scalar/reference values lost")
	}
}
