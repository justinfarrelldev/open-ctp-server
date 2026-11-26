package rules

import "testing"

func TestOrderedRecordNamesAreIndependentOfCaller(t *testing.T) {
	p := &OriginalAIProgram{orderedIdentities: map[string][]originalAIRecordIdentity{"Goal": {{id: "second-lexically"}, {id: "first-lexically"}}}}
	names := p.RecordIDs("Goal")
	names[0] = "overwritten"
	again := p.RecordIDs("Goal")
	if len(again) != 2 || again[0] != "second-lexically" || again[1] != "first-lexically" || p.RecordIDs("missing") != nil {
		t.Fatal("ordered identities changed")
	}
}

func TestStaticRecordViewReadsOnlySelectedValues(t *testing.T) {
	p := &OriginalAIProgram{records: map[string]map[string]RetailRawRecord{"Goal": {"x": {ID: "X", Fields: []RetailRawField{{Key: "TargetType", Values: []string{"City"}}, {Key: "Child", Fields: make([]RetailRawField, 120)}}}}}, ordinals: map[string]map[string]int{"Goal": {"x": 3}}}
	view, ok := p.RecordView("Goal", "X")
	if !ok || view.ID != "X" || view.Ordinal != 3 {
		t.Fatal("wrong identity")
	}
	values := view.Values("TargetType")
	values[0] = "changed"
	if view.Values("TargetType")[0] != "City" {
		t.Fatal("returned writable program fields")
	}
	if n := testing.AllocsPerRun(20, func() { _, _ = p.RecordView("Goal", "x") }); n != 0 {
		t.Fatalf("static view allocated %.0f times", n)
	}
}
