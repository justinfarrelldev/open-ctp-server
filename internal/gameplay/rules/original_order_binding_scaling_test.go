package rules

import "testing"

func TestNativeOrderPriceLookupDoesNotAllocatePerActorOrTarget(t *testing.T) {
	runtime := nativePartyBindingRuntime(t)
	runtime.Orders = append(runtime.Orders, embassyBindingRecord())
	runtime.OrderBindings = append(runtime.OrderBindings, RuntimeOrderBinding{Command: "establish-embassy", OrderID: "ORDER_ESTABLISH_EMBASSY"})
	allocations := testing.AllocsPerRun(1000, func() {
		payment, bound, err := OriginalOrderPaymentForCommand(runtime, "establish-embassy")
		if err != nil || !bound || payment.Move != 100 {
			panic("native bound price unavailable")
		}
	})
	if allocations != 0 {
		t.Fatalf("immutable native price lookup allocates %.1f times per actor/target", allocations)
	}
}
