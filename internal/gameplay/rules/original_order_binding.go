package rules

import (
	"fmt"
	"math"
)

const OriginalOrderBindingsVersion = "ctp2-2003-shared-order-bindings-v1"

type RuntimeOrderBinding struct {
	Command string `json:"command"`
	OrderID string `json:"order_id"`
}
type OriginalOrderPayment struct{ Gold, Move int }

// This version starts with the audited flat party body. Each additional command
// must have an explicit pinned binding and independently implemented mechanics;
// adding support cannot silently change unbound commands in existing pins.
func partyOrderShape(order RuntimeOrderDefinition) bool {
	return order.ID == "ORDER_THROW_PARTY" && order.EventName == "ThrowPartyOrder" && order.Range != nil && *order.Range == 1 && len(order.UnitPretest) == 1 && order.UnitPretest[0] == "ThrowParty" && len(order.TargetPretest) == 1 && order.TargetPretest[0] == "EnemyCity" && !order.IsTeleport
}
func validateRuntimeOrderBindings(runtime RuntimeRules) error {
	if runtime.OrderBindingsVersion == "" && len(runtime.OrderBindings) == 0 {
		return nil
	}
	if runtime.OrderBindingsVersion != OriginalOrderBindingsVersion || len(runtime.OrderBindings) != 1 || runtime.UnitActionStateVersion != OriginalUnitActionStateVersion {
		return fmt.Errorf("unsupported/incomplete native ordinary order bindings")
	}
	if err := ValidateRuntimeOrders(runtime.OrderSchemaVersion, runtime.OrderSourceSHA256, runtime.Orders); err != nil {
		return err
	}
	binding := runtime.OrderBindings[0]
	if binding.Command != "throw-party" || binding.OrderID != "ORDER_THROW_PARTY" {
		return fmt.Errorf("unsupported native ordinary event/command mapping")
	}
	_, bound, err := OriginalOrderPaymentForCommand(runtime, binding.Command)
	if err != nil {
		return err
	}
	if !bound {
		return fmt.Errorf("missing native ordinary execution order")
	}
	return nil
}

// OriginalOrderPaymentForCommand returns the SINGLE pinned ordinary fee/move
// price. It never substitutes another event, MOVE, or record zero (AI-044), and
// never adds the duplicate flat-party SubGold callback (AI-043). Legacy absence
// remains unbound; these are not AI-specific resources or a private wallet.
func OriginalOrderPaymentForCommand(runtime RuntimeRules, command string) (OriginalOrderPayment, bool, error) {
	if runtime.OrderBindingsVersion == "" && len(runtime.OrderBindings) == 0 {
		return OriginalOrderPayment{}, false, nil
	}
	if runtime.OrderBindingsVersion != OriginalOrderBindingsVersion || len(runtime.OrderBindings) != 1 {
		return OriginalOrderPayment{}, false, fmt.Errorf("unsupported native execution binding version/table")
	}
	binding := runtime.OrderBindings[0]
	if binding.Command != "throw-party" || binding.OrderID != "ORDER_THROW_PARTY" {
		return OriginalOrderPayment{}, false, fmt.Errorf("unsupported native execution binding")
	}
	if command != binding.Command {
		return OriginalOrderPayment{}, false, nil
	}
	var found *RuntimeOrderDefinition
	for index := range runtime.Orders {
		order := &runtime.Orders[index]
		if order.ID == binding.OrderID {
			if found != nil {
				return OriginalOrderPayment{}, false, fmt.Errorf("ambiguous native execution order")
			}
			found = order
		}
	}
	if found == nil || !partyOrderShape(*found) || found.Gold < 0 || int64(found.Gold) > math.MaxInt32 || found.Move < 0 || int64(found.Move) > math.MaxInt32 {
		return OriginalOrderPayment{}, false, fmt.Errorf("missing/unsupported native order event/price binding")
	}
	return OriginalOrderPayment{Gold: found.Gold, Move: found.Move}, true, nil
}
func projectOriginalOrderBindings(runtime *RuntimeRules, source RetailRules) {
	if runtime.UnitActionStateVersion != OriginalUnitActionStateVersion || source.Constants.MaximumPartyCost == nil {
		return
	}
	for _, order := range runtime.Orders {
		if partyOrderShape(order) && order.Gold == *source.Constants.MaximumPartyCost {
			runtime.OrderBindingsVersion = OriginalOrderBindingsVersion
			runtime.OrderBindings = []RuntimeOrderBinding{{Command: "throw-party", OrderID: order.ID}}
			return
		}
	}
}
