package ai

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Current physical aliases and absorbed slots are a derivation of the immutable
// source births plus actual completed Group_With receipts, never independent
// mutable references. Domain transitions additionally re-run the real body.
func validateOwnedRallySlotHistory(ctx context.Context, input ControllerInput, p OwnedRallyPass) error {
	if len(p.Merges) > len(p.OriginalSlots) {
		return fmt.Errorf("owned rally merge history exceeds source slots")
	}
	slots := make([]OwnedRallyPassSlot, len(p.OriginalSlots))
	index := make(map[string]int, len(slots))
	for i, slot := range p.OriginalSlots {
		slots[i] = slot
		slots[i].UnitIDs = append([]string(nil), slot.UnitIDs...)
		index[slot.ID] = i
	}
	advanceIndex := 0
	lastSerial := uint64(0)
	for _, merge := range p.Merges {
		if err := ctx.Err(); err != nil {
			return err
		}
		action, group := merge.Action, merge.Group
		if err := validateOwnedRallyGroup(ctx, input, group); err != nil {
			return err
		}
		target, knownTarget := index[action.ActorID]
		source, knownSource := index[action.OtherID]
		if action.Kind != retail.RallyGroup || action.ID != group.TaskID || action.Serial <= lastSerial || action.Serial > p.Protocol.Serial || action.Revision > group.CreatedRevision || action.ActorUnits != int64(len(group.TargetUnits)) || action.OtherUnits != int64(len(group.Transfers)+len(group.SourceRemainder)) || !knownTarget || !knownSource || target == source || slots[target].Absorbed || slots[source].Absorbed || slots[target].AgentID != group.TargetAgentID || slots[source].AgentID != group.SourceAgentID {
			return fmt.Errorf("owned rally merge receipt/source alias is invalid")
		}
		lastSerial = action.Serial
		found := false
		for advanceIndex < len(p.Protocol.Advances) {
			advance := p.Protocol.Advances[advanceIndex]
			advanceIndex++
			if !advance.DeadSkip && advance.PrimaryID == action.ActorID && advance.PartnerID == action.OtherID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("owned rally merged without historical source cursor progress")
		}
		for _, pair := range []struct{ expected, actual []string }{{slots[target].UnitIDs, group.TargetUnits}, {slots[source].UnitIDs, append(append([]string(nil), group.Transfers...), group.SourceRemainder...)}} {
			allowed := make(map[string]bool, len(pair.expected))
			for _, id := range pair.expected {
				allowed[id] = true
			}
			for _, id := range pair.actual {
				if !allowed[id] {
					return fmt.Errorf("owned rally merge borrowed another logical slot member")
				}
			}
		}
		slots[target].AgentID = "army:" + group.TargetArmyID
		slots[target].UnitIDs = append(append([]string(nil), group.TargetUnits...), group.Transfers...)
		if len(group.SourceRemainder) == 0 {
			slots[source].Absorbed = true
		} else {
			slots[source].UnitIDs = append([]string(nil), group.SourceRemainder...)
		}
	}
	if len(slots) == 0 && len(p.Slots) == 0 {
		return ctx.Err()
	}
	if !reflect.DeepEqual(slots, p.Slots) {
		return fmt.Errorf("owned rally physical aliases/members differ from source merge history")
	}
	return ctx.Err()
}
