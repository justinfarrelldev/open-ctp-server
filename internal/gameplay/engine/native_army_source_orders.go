package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeArmyOrdersVersion = "ctp2-source-army-orders-v1"

// ArmyData constructs an empty PointerList<Order>. Presence records only the
// joined empty-list state; nil is UNKNOWN old/unjoined history. This is not the
// server's persistent MovementOrders list or a Unit's current movement path.
// Positive source order queues and their execution remain unjoined.
type NativeArmyOrders struct {
	Version string `json:"version"`
	Empty   bool   `json:"empty"`
}

func (p *NativeArmyOrders) UnmarshalJSON(raw []byte) error {
	type plain NativeArmyOrders
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeArmyOrdersVersion || !next.Empty {
		return fmt.Errorf("unsupported source army order history")
	}
	*p = NativeArmyOrders(next)
	return nil
}

// Ordinary physical handlers may issue/clear orders even without movement or
// casualties. Until their actual queue writers are joined, invalidate own order
// knowledge at the real body boundary. Country/diplomatic/economic bodies do not
// pass the existing semantic physical-command decoder and cannot erase it.
func invalidateNativeArmyOrdersForBody(state *State, command Command, runtime *rules.RuntimeRules) {
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return
	}
	physical := command.Type == CommandSetMovementOrder || command.Type == CommandCancelMovementOrder
	if !physical {
		version := ""
		if runtime.NativeNuclearAttack != nil && command.Type == CommandNuclearAttack {
			version = rules.NativeNuclearAttackVersion
		}
		_, _, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, version)
		physical = err == nil
	}
	if !physical {
		return
	}
	for i := range state.Armies {
		if state.Armies[i].OwnerID == command.ActorPlayerID {
			state.Armies[i].NativeOrders = nil
		}
	}
}

func nativeArmyOrdersKnownEmpty(army Army) bool {
	return army.NativeOrders != nil && army.NativeOrders.Version == nativeArmyOrdersVersion && army.NativeOrders.Empty
}
