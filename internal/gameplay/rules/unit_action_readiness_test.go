package rules

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func actionBool(value bool) *bool { return &value }
func TestUnitActionStatePolicyIsClosedOptionalAndCannotAssumeAbsentCost(t *testing.T) {
	rt := settlementRuntimeFixture()
	legacy, _, err := CanonicalRuntimeDefinitions(rt)
	if err != nil || bytes.Contains(legacy, []byte("unit_action_state_version")) {
		t.Fatal("legacy action profile omission changed")
	}
	rt.UnitActionStateVersion = OriginalUnitActionStateVersion
	rt.Movement.Configured = true
	rt.Movement.RetailMovementVersion = 1
	rt.Constants.SpecialActionMoveCost = 100
	raw, hash, err := CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*RuntimeRules){func(r *RuntimeRules) { r.UnitActionStateVersion = "future" }, func(r *RuntimeRules) { r.Movement.Configured = false }, func(r *RuntimeRules) { r.Movement.RetailMovementVersion = 0 }, func(r *RuntimeRules) { r.Constants.SpecialActionMoveCost = 0 }} {
		candidate := cloneRuntime(rt)
		change(&candidate)
		raw, hash, err := CanonicalRuntimeDefinitions(candidate)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("unsupported/incomplete native action history pin admitted")
		}
	}
	path := filepath.Join(t.TempDir(), "Orders.txt")
	if err := os.WriteFile(path, []byte(originalOrdersFixture), 0600); err != nil {
		t.Fatal(err)
	}
	orders, _, err := loadRetailOrders(path)
	if err != nil {
		t.Fatal(err)
	}
	data := RetailRules{Orders: orders}
	if ProjectRetailRuntime(data).UnitActionStateVersion != "" {
		t.Fatal("absent native current-action cost certified")
	}
	data.Constants.SpecialActionMoveCost = 100
	nativeCost := 100.0
	data.Constants.NativeSpecialActionMoveCost = &nativeCost
	if ProjectRetailRuntime(data).UnitActionStateVersion != OriginalUnitActionStateVersion {
		t.Fatal("explicit original-order import lost native current-action history")
	}
	data.Orders = nil
	if ProjectRetailRuntime(data).UnitActionStateVersion != "" {
		t.Fatal("ordinary legacy import silently activated new tracking")
	}
}
func TestRawSpecialCostCannotCertifyTruncatedNativeThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Const.txt")
	if err := os.WriteFile(path, []byte("SPECIAL_ACTION_MOVE_COST 100.75\n"), 0600); err != nil {
		t.Fatal(err)
	}
	constants, err := loadRetailConstants(path)
	if err != nil {
		t.Fatal(err)
	}
	orderPath := filepath.Join(t.TempDir(), "Orders.txt")
	if err := os.WriteFile(orderPath, []byte(originalOrdersFixture), 0600); err != nil {
		t.Fatal(err)
	}
	orders, _, err := loadRetailOrders(orderPath)
	if err != nil {
		t.Fatal(err)
	}
	if ProjectRetailRuntime(RetailRules{Constants: constants, Orders: orders}).UnitActionStateVersion != "" {
		t.Fatal("lossy truncated legacy cost was certified as native readiness threshold")
	}
}
func TestNativeSpecialReadinessRejectsInvalidAndCancelledInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := OriginalSpecialReadiness(ctx, actionBool(true), 0, 100, nil, nil); err == nil {
		t.Fatal("cancelled FIRST MOVE returned readiness")
	}
	if _, _, err := OriginalSpecialReadiness(nil, actionBool(true), 0, 100, nil, nil); err == nil {
		t.Fatal("nil context accepted")
	}
	for _, pair := range [][2]int{{-1, 100}, {0, 0}, {0, -1}} {
		if _, _, err := OriginalSpecialReadiness(context.Background(), actionBool(true), pair[0], pair[1], nil, nil); err == nil {
			t.Fatal("invalid resource/cost allowed before early branch")
		}
	}
}

// UnitData::CanPerformSpecialAction: FIRST MOVE overrides later gates, then
// current MP >= SpecialActionMoveCost, then NOT used-special and NOT fought.
func TestNativeSpecialReadinessRetainsBranchOrderAndMissingFlagKnowledge(t *testing.T) {
	cases := []struct {
		first        *bool
		movement     int
		used, fought *bool
		ready, known bool
	}{{actionBool(true), 0, actionBool(true), actionBool(true), true, true}, {actionBool(false), 99, nil, nil, false, true}, {actionBool(false), 100, actionBool(false), actionBool(false), true, true}, {actionBool(false), 100, actionBool(true), nil, false, true}, {actionBool(false), 100, nil, actionBool(true), false, true}, {actionBool(false), 100, nil, nil, false, false}, {nil, 99, nil, nil, false, false}, {nil, 100, actionBool(false), actionBool(false), true, true}, {nil, 100, actionBool(true), actionBool(false), false, false}}
	for _, test := range cases {
		ready, known, err := OriginalSpecialReadiness(context.Background(), test.first, test.movement, 100, test.used, test.fought)
		if err != nil || ready != test.ready || known != test.known {
			t.Fatalf("native readiness %+v -> %t/%t %v", test, ready, known, err)
		}
	}
}
