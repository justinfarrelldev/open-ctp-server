package rules

import "testing"

func TestPackedRetailFieldCloneIsOwned(t *testing.T) {
	fields := make([]RetailRawField, 64)
	for i := range fields {
		fields[i] = RetailRawField{Key: "K", Values: []string{"v"}, Fields: []RetailRawField{{Key: "C", Values: []string{"c"}}}}
	}
	got := cloneRetailFields(fields)
	got[0].Values[0] = "different"
	got[0].Fields[0].Values[0] = "changed"
	got[0].Fields = append(got[0].Fields, RetailRawField{})
	if fields[0].Values[0] != "v" || fields[0].Fields[0].Values[0] != "c" || got[1].Fields[0].Key != "C" {
		t.Fatal("clone aliases input or adjacent subtree")
	}
	if n := testing.AllocsPerRun(20, func() { _ = cloneRetailFields(fields) }); n > 3 {
		t.Fatalf("nested record clone: %.0f allocations", n)
	}
}
