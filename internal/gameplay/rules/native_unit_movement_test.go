package rules

import (
	"encoding/json"
	"testing"
)

// UnitRecord.cpp ctor MaxMovePoints=0; its actual assignment is GetFloatAssignment.
func TestNativeUnitMovementRawDoubleFlagsAndActualDefault(t *testing.T) {
	profiles, err := CompileNativeUnitMovement([]byte("UNIT_A { MaxMovePoints 2.25\nLossMoveToDmgNone }\nUNIT_B { LossMoveToDmgTwo }"))
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 2 || profiles[0].Maximum != 2.25 || !profiles[0].MaximumDeclared || !profiles[0].LossMoveNone || profiles[1].Maximum != 0 || profiles[1].MaximumDeclared || !profiles[1].LossMoveTwo {
		t.Fatal(profiles)
	}
	for _, raw := range []string{"UNIT_A {MaxMovePoints 1\nMaxMovePoints 2}", "UNIT_A {MaxMovePoints NaN}", "UNIT_A {LossMoveToDmgNone 0}", "UNIT_A {MaxMovePoints -1}"} {
		if _, err := CompileNativeUnitMovement([]byte(raw)); err == nil {
			t.Fatal("ambiguous/unsafe source accepted", raw)
		}
	}
	raw, err := json.Marshal(profiles[0])
	if err != nil {
		t.Fatal(err)
	}
	var got RuntimeNativeUnitMovement
	if err := json.Unmarshal(raw, &got); err != nil || got != profiles[0] {
		t.Fatal(got, err)
	}
	if err := json.Unmarshal([]byte(`{"version":"ctp2-source-unit-movement-v1","maximum":2.25}`), &got); err == nil {
		t.Fatal("partial movement profile accepted")
	}
}
