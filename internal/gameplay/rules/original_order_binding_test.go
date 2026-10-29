package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func nativePartyBindingRuntime(t *testing.T) RuntimeRules {
	t.Helper()
	runtime := settlementRuntimeFixture()
	runtime.UnitActionStateVersion = OriginalUnitActionStateVersion
	runtime.Movement.Configured = true
	runtime.Movement.RetailMovementVersion = 1
	runtime.Constants.SpecialActionMoveCost = 100
	distance := 1
	runtime.OrderSchemaVersion = OriginalOrderSchemaVersion
	runtime.Orders = []RuntimeOrderDefinition{{ID: "ORDER_THROW_PARTY", SourceIndex: 0, EventName: "ThrowPartyOrder", Gold: 500, Move: 100, Range: &distance, TargetPretest: []string{"EnemyCity"}, UnitPretest: []string{"ThrowParty"}}}
	runtime.OrderBindingsVersion = OriginalOrderBindingsVersion
	runtime.OrderBindings = []RuntimeOrderBinding{{Command: "throw-party", OrderID: "ORDER_THROW_PARTY"}}
	return runtime
}
func TestNativeOrdinaryPartyPaymentBindsOnlyItsExactPinnedExecutionRecord(t *testing.T) {
	runtime := nativePartyBindingRuntime(t)
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	payment, bound, err := OriginalOrderPaymentForCommand(compiled, "throw-party")
	if err != nil || !bound || payment.Gold != 500 || payment.Move != 100 {
		t.Fatalf("single ordinary native party payment %+v/%t/%v", payment, bound, err)
	}
	if _, bound, err := OriginalOrderPaymentForCommand(compiled, "investigate-city"); err != nil || bound {
		t.Fatal("unbound command borrowed flat party prices")
	}
	runtime.OrderBindingsVersion = ""
	runtime.OrderBindings = nil
	legacy, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil || bytes.Contains(legacy, []byte("order_bindings")) {
		t.Fatal("legacy pins acquired native execution policy")
	}
	if _, bound, err := OriginalOrderPaymentForCommand(runtime, "throw-party"); err != nil || bound {
		t.Fatal("legacy original-order tables silently activated new party costs")
	}
}
func TestNativeOrdinaryOrderBindingRejectsMissingAmbiguousUnsupportedOrMismatchedRecords(t *testing.T) {
	for _, change := range []func(*RuntimeRules){func(r *RuntimeRules) { r.OrderBindingsVersion = "future" }, func(r *RuntimeRules) { r.OrderBindings[0].OrderID = "ORDER_MISSING" }, func(r *RuntimeRules) { r.OrderBindings[0].Command = "unsupported" }, func(r *RuntimeRules) { r.OrderBindings = append(r.OrderBindings, r.OrderBindings[0]) }, func(r *RuntimeRules) { r.Orders[0].EventName = "UnsupportedEvent" }, func(r *RuntimeRules) { r.UnitActionStateVersion = "" }, func(r *RuntimeRules) { r.Orders[0].UnitPretest = []string{"None"} }, func(r *RuntimeRules) { r.Orders[0].TargetPretest = []string{"None"} }} {
		r := nativePartyBindingRuntime(t)
		change(&r)
		raw, hash, err := CanonicalRuntimeDefinitions(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("unsafe native event/command binding was admitted")
		}
	}
}
func TestRawPartyCostMustAgreeBeforeExplicitOriginalImportActivatesSharedBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Const.txt")
	if err := os.WriteFile(path, []byte("SPECIAL_ACTION_MOVE_COST 100.0\nMAX_PARTY_COST 500\n"), 0600); err != nil {
		t.Fatal(err)
	}
	constants, err := loadRetailConstants(path)
	if err != nil {
		t.Fatal(err)
	}
	orderPath := filepath.Join(t.TempDir(), "Orders.txt")
	if err := os.WriteFile(orderPath, []byte(`ORDER_THROW_PARTY { Gold 500 Move 100 EventName "ThrowPartyOrder" TargetPretest:EnemyCity UnitPretest_ThrowParty Range 1 }`), 0600); err != nil {
		t.Fatal(err)
	}
	orders, _, err := loadRetailOrders(orderPath)
	if err != nil {
		t.Fatal(err)
	}
	source := RetailRules{Constants: constants, Orders: orders}
	projected := ProjectRetailRuntime(source)
	if projected.OrderBindingsVersion != OriginalOrderBindingsVersion || len(projected.OrderBindings) != 1 {
		t.Fatal("matching explicit source party data lost shared single-payment binding")
	}
	*source.Constants.MaximumPartyCost = 501
	if len(ProjectRetailRuntime(source).OrderBindings) != 0 {
		t.Fatal("mismatched party maximum/order prices were guessed/summed")
	}
	source.Constants.MaximumPartyCost = nil
	projected = ProjectRetailRuntime(source)
	if len(projected.OrderBindings) != 0 {
		t.Fatal("absent maximum party cost was guessed from lossy legacy pricing")
	}
}
