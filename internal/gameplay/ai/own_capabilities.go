package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Movement is Pretest_Bid's combined base/cargo mask, NOT a claim that the
// top-level mover can traverse terrain or that an ordinary order is legal.
type OwnedArmyCapabilities struct {
	AgentID                                        string
	Transports, MaximumCargoSlots, EmptyCargoSlots int64
	HasCargo, CanNukeCity                          bool
	Movement                                       rules.NativeMovementMask
	MovementKnown                                  bool
	LandOrMountain, Air                            retail.GoalDecision
}

// BidFacts requires the actual CURRENT goal's needed/committed transport counts.
// It fills only owned source predicates, never defaults target/fuel/order/entry
// intelligence into a permission. Returned pointers own copied scalar values.
func (c OwnedArmyCapabilities) BidFacts(neededTransport, committedTransport int64) retail.GoalBidPretestFacts {
	facts := retail.GoalBidPretestFacts{Transports: &c.Transports, MaximumCargoSlots: &c.MaximumCargoSlots, EmptyCargoSlots: &c.EmptyCargoSlots, HasCargo: &c.HasCargo, CanNukeCity: &c.CanNukeCity, NeededTransport: neededTransport, CommittedTransport: committedTransport}
	if c.LandOrMountain.Known {
		facts.MovementLandOrMountain = &c.LandOrMountain.Value
	}
	if c.Air.Known {
		facts.MovementAir = &c.Air.Value
	}
	return facts
}

// Nil profiles can also mean an unsupported loader extension, not a proof
// that the missing mask is limited to the seven admitted original flags.
const unknownMovementBits = ^rules.NativeMovementMask(0)

type ownMovementKnowledge struct{ certain, possible rules.NativeMovementMask }

func (k ownMovementKnowledge) hasAny(mask rules.NativeMovementMask) retail.GoalDecision {
	if k.certain&mask != 0 {
		return retail.GoalDecision{Value: true, Known: true}
	}
	if k.possible&mask == 0 {
		return retail.GoalDecision{Known: true}
	}
	return retail.GoalDecision{}
}
func ownMovementIntersection(ctx context.Context, ids []string, frame ownedResourceFrame) (ownMovementKnowledge, error) {
	result := ownMovementKnowledge{certain: unknownMovementBits, possible: unknownMovementBits}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return ownMovementKnowledge{}, err
		}
		definition := frame.definitions[frame.own[id].TypeID]
		if definition.Mobility == nil {
			result.certain = 0
			continue
		}
		result.certain &= definition.Mobility.Movement
		result.possible &= definition.Mobility.Movement
	}
	return result, nil
}

// observeOwnedCapabilities follows ArmyData GetMovementType/GetCargoMovementType
// intersections then HasCargo's OR, GetCargo's free counts and top-level-only
// CanNukeCity. AI-018 avoids nullable cargo calls; no lossy domain is guessed.
func observeOwnedCapabilities(ctx context.Context, frame ownedResourceFrame) ([]OwnedArmyCapabilities, error) {
	var result []OwnedArmyCapabilities
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		caps := OwnedArmyCapabilities{AgentID: agent.Agent.ID, HasCargo: len(agent.CargoIDs) > 0}
		movement, err := ownMovementIntersection(ctx, agent.UnitIDs, frame)
		if err != nil {
			return nil, err
		}
		if caps.HasCargo {
			cargo, err := ownMovementIntersection(ctx, agent.CargoIDs, frame)
			if err != nil {
				return nil, err
			}
			movement.certain |= cargo.certain
			movement.possible |= cargo.possible
		}
		caps.MovementKnown = movement.certain == movement.possible
		if caps.MovementKnown {
			caps.Movement = movement.certain
		}
		caps.LandOrMountain = movement.hasAny(rules.NativeMoveLand | rules.NativeMoveMountain)
		caps.Air = movement.hasAny(rules.NativeMoveAir)
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			definition := frame.definitions[frame.own[id].TypeID]
			if definition.TransportCapacity > 0 {
				caps.Transports++
			}
			if caps.MaximumCargoSlots > math.MaxInt32-int64(definition.TransportCapacity) {
				return nil, fmt.Errorf("owned maximum cargo slots exceed source checked count bound")
			}
			caps.MaximumCargoSlots += int64(definition.TransportCapacity)
			caps.CanNukeCity = caps.CanNukeCity || definition.OriginalClass.Nuclear
		}
		caps.EmptyCargoSlots = caps.MaximumCargoSlots - int64(len(agent.CargoIDs))
		if caps.EmptyCargoSlots < 0 || caps.EmptyCargoSlots != agent.Agent.Strength.Transport {
			return nil, fmt.Errorf("owned cargo graph/free-strength counts disagree")
		}
		result = append(result, caps)
	}
	return result, nil
}
