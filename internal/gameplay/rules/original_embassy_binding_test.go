package rules

import "testing"

func embassyBindingRecord() RuntimeOrderDefinition {
	distance := 1
	return RuntimeOrderDefinition{ID: "ORDER_ESTABLISH_EMBASSY", SourceIndex: 1, EventName: "EstablishEmbassyOrder", Gold: 0, Move: 100, Range: &distance, UnitPretest: []string{"EstablishEmbassy"}, TargetPretest: []string{"EnemyCity"}}
}
func TestNativeEmbassyAndPartyHaveIndependentExplicitBindingsAndLegacyAbsence(t *testing.T) {
	r := nativePartyBindingRuntime(t)
	r.Orders = append(r.Orders, embassyBindingRecord())
	r.OrderBindings = append(r.OrderBindings, RuntimeOrderBinding{Command: "establish-embassy", OrderID: "ORDER_ESTABLISH_EMBASSY"})
	raw, hash, err := CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	embassy, bound, err := OriginalOrderPaymentForCommand(compiled, "establish-embassy")
	if err != nil || !bound || embassy.Gold != 0 || embassy.Move != 100 {
		t.Fatalf("native embassy payment %+v/%t/%v", embassy, bound, err)
	}
	party, bound, err := OriginalOrderPaymentForCommand(compiled, "throw-party")
	if err != nil || !bound || party.Gold != 500 {
		t.Fatal("embassy stole party's pinned price")
	}
	r.OrderBindings = r.OrderBindings[:1]
	raw, hash, err = CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err = CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, bound, err := OriginalOrderPaymentForCommand(compiled, "establish-embassy"); err != nil || bound {
		t.Fatal("existing party-only v1 pin silently activated native embassy")
	}
	r.OrderBindings = []RuntimeOrderBinding{{Command: "establish-embassy", OrderID: "ORDER_ESTABLISH_EMBASSY"}}
	raw, hash, err = CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err = CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, bound, err := OriginalOrderPaymentForCommand(compiled, "throw-party"); err != nil || bound {
		t.Fatal("embassy-only binding inferred native flat-party semantics")
	}
}
