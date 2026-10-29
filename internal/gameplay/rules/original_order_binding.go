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
type nativeOrderBody struct{ command, orderID, event, ability string }

// Support is per explicitly saved command binding, not merely per version.
// Extending this registry cannot change unbound commands in existing v1 pins.
var nativeOrderBodies = []nativeOrderBody{
	{"throw-party", "ORDER_THROW_PARTY", "ThrowPartyOrder", "ThrowParty"},
	{"establish-embassy", "ORDER_ESTABLISH_EMBASSY", "EstablishEmbassyOrder", "EstablishEmbassy"},
}

func (body nativeOrderBody) matches(order RuntimeOrderDefinition) bool {
	return order.ID == body.orderID && order.EventName == body.event && order.Range != nil && *order.Range == 1 && len(order.UnitPretest) == 1 && order.UnitPretest[0] == body.ability && len(order.TargetPretest) == 1 && order.TargetPretest[0] == "EnemyCity" && !order.IsTeleport
}
func validateRuntimeOrderBindings(runtime RuntimeRules) error {
	if runtime.OrderBindingsVersion == "" && len(runtime.OrderBindings) == 0 {
		return nil
	}
	if runtime.UnitActionStateVersion != OriginalUnitActionStateVersion {
		return fmt.Errorf("incomplete native ordinary action history")
	}
	if err := ValidateRuntimeOrders(runtime.OrderSchemaVersion, runtime.OrderSourceSHA256, runtime.Orders); err != nil {
		return err
	}
	_, _, err := nativeBoundOrderPayment(runtime, "")
	return err
}

// Validate the whole small pinned table, even when the requested command is
// absent. No per-target map/slice allocation or mutable global cache is needed.
func nativeBoundOrderPayment(runtime RuntimeRules, command string) (OriginalOrderPayment, bool, error) {
	if runtime.OrderBindingsVersion != OriginalOrderBindingsVersion || len(runtime.OrderBindings) == 0 || len(runtime.OrderBindings) > len(nativeOrderBodies) {
		return OriginalOrderPayment{}, false, fmt.Errorf("unsupported/incomplete native execution binding version/table")
	}
	var result OriginalOrderPayment
	bound := false
	for bindingIndex, binding := range runtime.OrderBindings {
		var body *nativeOrderBody
		for index := range nativeOrderBodies {
			candidate := &nativeOrderBodies[index]
			if candidate.command == binding.Command && candidate.orderID == binding.OrderID {
				body = candidate
				break
			}
		}
		if body == nil {
			return OriginalOrderPayment{}, false, fmt.Errorf("unsupported native ordinary event/command mapping")
		}
		for _, previous := range runtime.OrderBindings[:bindingIndex] {
			if previous.Command == binding.Command {
				return OriginalOrderPayment{}, false, fmt.Errorf("duplicate native ordinary event/command mapping")
			}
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
		if found == nil || !body.matches(*found) || found.Gold < 0 || int64(found.Gold) > math.MaxInt32 || found.Move < 0 || int64(found.Move) > math.MaxInt32 {
			return OriginalOrderPayment{}, false, fmt.Errorf("missing/unsupported native order event/price binding")
		}
		if binding.Command == command {
			result = OriginalOrderPayment{Gold: found.Gold, Move: found.Move}
			bound = true
		}
	}
	return result, bound, nil
}

// OriginalOrderPaymentForCommand returns the SINGLE pinned ordinary fee/move
// price. It never substitutes another event, MOVE, or record zero (AI-044), and
// never adds the duplicate flat-party SubGold callback (AI-043). Legacy absence
// remains unbound; these are not AI-specific resources or a private wallet.
func OriginalOrderPaymentForCommand(runtime RuntimeRules, command string) (OriginalOrderPayment, bool, error) {
	if runtime.OrderBindingsVersion == "" && len(runtime.OrderBindings) == 0 {
		return OriginalOrderPayment{}, false, nil
	}
	return nativeBoundOrderPayment(runtime, command)
}
func projectOriginalOrderBindings(runtime *RuntimeRules, source RetailRules) {
	if runtime.UnitActionStateVersion != OriginalUnitActionStateVersion {
		return
	}
	for _, order := range runtime.Orders {
		for _, body := range nativeOrderBodies {
			if !body.matches(order) {
				continue
			}
			if body.command == "throw-party" && (source.Constants.MaximumPartyCost == nil || order.Gold != *source.Constants.MaximumPartyCost) {
				continue
			}
			runtime.OrderBindingsVersion = OriginalOrderBindingsVersion
			runtime.OrderBindings = append(runtime.OrderBindings, RuntimeOrderBinding{Command: body.command, OrderID: order.ID})
			break
		}
	}
}
