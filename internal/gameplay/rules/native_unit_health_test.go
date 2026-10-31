package rules

import (
	"encoding/json"
	"testing"
)

// UnitRecord::MaxHP is sint32; MaxHPr is a separate double with source ctor
// default1.0. It is NOT automatically reconstructed as1/MaxHP.
func TestNativeUnitHealthRawSourceMaximumAndSeparateReciprocal(t *testing.T) {
	rows, err := CompileNativeUnitHealth([]byte("UNIT_A { MaxHP 15 }\nUNIT_B { MaxHP 10\nMaxHPr 0.1 }"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Maximum != 15 || rows[0].MaximumReciprocal != 1 || rows[1].MaximumReciprocal != .1 || rows[1].SourceIndex != 1 {
		t.Fatal(rows)
	}
	for _, raw := range []string{"UNIT_A {}", "UNIT_A {MaxHP -1}", "UNIT_A {MaxHP 1.5}", "UNIT_A {MaxHP 2147483648}", "UNIT_A {MaxHP 10 MaxHPr NaN}", "UNIT_A {MaxHP 10 MaxHPr -1}", "UNIT_A {MaxHP 10 MaxHP 15}"} {
		if _, err := CompileNativeUnitHealth([]byte(raw)); err == nil {
			t.Fatal("unsafe source HP admitted", raw)
		}
	}
	raw, err := json.Marshal(rows[0])
	if err != nil {
		t.Fatal(err)
	}
	var got RuntimeNativeUnitHealth
	if err := json.Unmarshal(raw, &got); err != nil || got != rows[0] {
		t.Fatal(got, err)
	}
	for _, raw := range []string{`null`, `{}`, `{"version":"ctp2-source-unit-health-v1","unit_id":"UNIT_A","source_sha256":"a","source_index":0,"maximum":10,"maximum_reciprocal":1}`, `{"version":"ctp2-source-unit-health-v1","unit_id":"UNIT_A","source_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","source_index":0,"maximum":10,"maximum_reciprocal":null}`} {
		if err := json.Unmarshal([]byte(raw), &got); err == nil {
			t.Fatal("unclosed static HP", raw)
		}
	}
}
