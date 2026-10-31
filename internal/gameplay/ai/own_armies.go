package ai

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const maxExactOwnedStrength = int64(1<<53 - 1)

type OwnedArmyAgent struct {
	Kind, EntityID, TileID string
	InSpace, Civilian      bool
	UnitIDs, CargoIDs      []string
	Agent                  retail.AllocationAgent
}
type OwnedArmyObservation struct {
	PlayerID string
	Revision int64
	Turn     int
	Agents   []OwnedArmyAgent
}
type observedOwnGroup struct {
	kind, id, tile string
	space          bool
	members        []visibility.UnitProjection
}

func ownAgentKey(unit visibility.UnitProjection) (string, string, string) {
	if unit.ArmyID != "" {
		return "army:" + unit.ArmyID, "army", unit.ArmyID
	}
	return "unit:" + unit.ID, "unit", unit.ID
}
func ownObservationID(value string) bool {
	return strings.TrimSpace(value) != "" && utf8.ValidString(value)
}
func validateOwnedArmyUnit(unit visibility.UnitProjection, definition rules.RuntimeUnitDefinition) error {
	if !ownObservationID(unit.ID) || !ownObservationID(unit.TypeID) || unit.ArmyID != "" && !ownObservationID(unit.ArmyID) || unit.TransportID != "" && !ownObservationID(unit.TransportID) || definition.OriginalClass == nil || definition.OriginalClass.Version != rules.OriginalUnitClassVersion {
		return fmt.Errorf("owned army identity/original public classification unavailable")
	}
	health, err := ownedObservedUnitHealth(unit)
	if err != nil {
		return err
	}
	if health <= 0 || health > math.MaxInt32 {
		return fmt.Errorf("invalid owned army hitpoints")
	}
	for _, value := range []int{unit.CargoCapacity, definition.ProductionCost, definition.Attack, definition.Defense, definition.Ranged, definition.Firepower, definition.TransportCapacity} {
		if value < 0 || int64(value) > math.MaxInt32 {
			return fmt.Errorf("invalid owned army/type statistic")
		}
	}
	return nil
}
func ownedArmyProduct(attack, health, firepower int) (int64, error) {
	result := int64(attack)
	for _, factor := range []int{health, max(1, firepower)} {
		if result != 0 && int64(factor) > maxExactOwnedStrength/result {
			return 0, fmt.Errorf("owned army product exceeds exact safe strength range")
		}
		result *= int64(factor)
	}
	return result, nil
}
func addOwnedContributor(total retail.Strength, unit visibility.UnitProjection, definition rules.RuntimeUnitDefinition) (retail.Strength, error) {
	current, err := ownedObservedUnitHealth(unit)
	if err != nil {
		return retail.Strength{}, err
	}
	health := int(current) // source explicit sint32 HP cast, not display ceiling
	attack, err := ownedArmyProduct(definition.Attack, health, definition.Firepower)
	if err != nil {
		return retail.Strength{}, err
	}
	defense, err := ownedArmyProduct(definition.Defense, health, definition.Firepower)
	if err != nil {
		return retail.Strength{}, err
	}
	ranged, err := ownedArmyProduct(definition.Ranged, health, definition.Firepower)
	if err != nil {
		return retail.Strength{}, err
	}
	contribution := retail.Strength{Attack: float64(attack), Defense: float64(defense), Ranged: float64(ranged), Value: float64(definition.ProductionCost)}
	if definition.Defense > 0 {
		contribution.Defenders = 1
	}
	if definition.Ranged > 0 {
		contribution.RangedUnits = 1
	}
	for _, pair := range [][2]float64{{total.Attack, contribution.Attack}, {total.Defense, contribution.Defense}, {total.Ranged, contribution.Ranged}, {total.Value, contribution.Value}} {
		if pair[0] > float64(maxExactOwnedStrength)-pair[1] {
			return retail.Strength{}, fmt.Errorf("owned army sum exceeds exact safe strength range")
		}
	}
	return total.Add(contribution)
}
func observeOwnGroup(ctx context.Context, key string, group observedOwnGroup, cargo map[string][]visibility.UnitProjection, definitions map[string]rules.RuntimeUnitDefinition) (OwnedArmyAgent, error) {
	result := OwnedArmyAgent{Kind: group.kind, EntityID: group.id, TileID: group.tile, InSpace: group.space, Civilian: true, Agent: retail.AllocationAgent{ID: key, Executable: true, NeedsOrders: true}}
	class := retail.AgentClassFacts{}
	nuclear := false
	result.Agent.Strength.Agents = int64(len(group.members))
	for _, unit := range group.members {
		if err := ctx.Err(); err != nil {
			return OwnedArmyAgent{}, err
		}
		definition := definitions[unit.TypeID]
		profile := definition.OriginalClass
		result.UnitIDs = append(result.UnitIDs, unit.ID)
		result.Civilian = result.Civilian && profile.Civilian
		class.Special = class.Special || !profile.VisionStandard || definition.Attack <= 0
		class.CanAttack = class.CanAttack || definition.Attack > 0
		class.CanDefend = class.CanDefend || definition.Defense > 0
		class.Capture = class.Capture || profile.CanCaptureCity
		class.ZOC = class.ZOC || definition.ZOC
		class.Bombard = class.Bombard || profile.CanBombard
		class.Sea = class.Sea || profile.SeaMovement
		class.Transport = class.Transport || definition.TransportCapacity > 0
		nuclear = nuclear || profile.Nuclear
		loaded := cargo[unit.ID]
		empty := int64(definition.TransportCapacity) - int64(len(loaded))
		if empty < 0 || result.Agent.Strength.Transport > math.MaxInt32-empty {
			return OwnedArmyAgent{}, fmt.Errorf("owned cargo exceeds pinned source slots/count range")
		}
		result.Agent.Strength.Transport += empty
		contributors := loaded
		if len(contributors) == 0 {
			contributors = []visibility.UnitProjection{unit}
		}
		for _, contributor := range contributors {
			if err := ctx.Err(); err != nil {
				return OwnedArmyAgent{}, err
			}
			if contributor.ID != unit.ID {
				result.CargoIDs = append(result.CargoIDs, contributor.ID)
			}
			updated, err := addOwnedContributor(result.Agent.Strength, contributor, definitions[contributor.TypeID])
			if err != nil {
				return OwnedArmyAgent{}, err
			}
			result.Agent.Strength = updated
		}
	}
	if nuclear {
		class.Special = true
		class.CanAttack = false
		class.CanDefend = false
		class.Capture = false
		class.ZOC = false
		class.Bombard = false
	}
	result.Agent.Class = retail.AgentClass(class)
	return result, nil
}
func observedOwnOrders(ctx context.Context, projection visibility.Projection, units map[string]visibility.UnitProjection, groups map[string]*observedOwnGroup) (map[string]bool, error) {
	ordered := make(map[string]bool)
	for _, order := range projection.MovementOrders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if order.PlayerID != projection.ViewerPlayerID {
			continue
		}
		unit, exists := units[order.UnitID]
		if !exists || unit.TransportID != "" || unit.ArmyID != order.ArmyID || order.CommandID == "" {
			return nil, fmt.Errorf("invalid owned army order reference")
		}
		key, _, _ := ownAgentKey(unit)
		group := groups[key]
		if ordered[key] || len(order.UnitIDs) != len(group.members) {
			return nil, fmt.Errorf("duplicate/incomplete owned army order")
		}
		seen := make(map[string]bool, len(order.UnitIDs))
		for _, id := range order.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			member, ok := units[id]
			memberKey, _, _ := ownAgentKey(member)
			if !ok || member.TransportID != "" || memberKey != key || seen[id] {
				return nil, fmt.Errorf("owned order references missing/repeated/foreign army member")
			}
			seen[id] = true
		}
		ordered[key] = true
	}
	return ordered, nil
}

// ObserveOwnedArmies prepares source scheduler agents at a RESET-execution pass
// boundary. It reads only owner units/public profiles and owner movement orders.
// Within a pass, use durable execution flags instead of resetting them here.
// Cargo is not an independent agent; source loaded-carrier strength substitutes
// cargo with its OWN hitpoints (AI-018), safely representing absent lists empty.
// This does not create source scheduler squad grouping, bids, targets or orders.
func ObserveOwnedArmies(ctx context.Context, projection visibility.Projection) (OwnedArmyObservation, error) {
	if ctx == nil {
		return OwnedArmyObservation{}, fmt.Errorf("owned army observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return OwnedArmyObservation{}, err
	}
	if !ownObservationID(projection.ViewerPlayerID) || projection.Revision < 0 || projection.Turn < 0 || projection.Rules == nil || len(projection.Units) > retail.MaxAnalysisGridCells || len(projection.Rules.Units) > retail.MaxAnalysisGridCells || len(projection.MovementOrders) > retail.MaxAnalysisGridCells {
		return OwnedArmyObservation{}, fmt.Errorf("invalid/incomplete owned army frame")
	}
	definitions := make(map[string]rules.RuntimeUnitDefinition, len(projection.Rules.Units))
	for _, definition := range projection.Rules.Units {
		if err := ctx.Err(); err != nil {
			return OwnedArmyObservation{}, err
		}
		if !ownObservationID(definition.ID) {
			return OwnedArmyObservation{}, fmt.Errorf("invalid public army type ID")
		}
		if _, duplicate := definitions[definition.ID]; duplicate {
			return OwnedArmyObservation{}, fmt.Errorf("duplicate public army type")
		}
		definitions[definition.ID] = definition
	}
	own := make(map[string]visibility.UnitProjection)
	ownOrder := make([]visibility.UnitProjection, 0)
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return OwnedArmyObservation{}, err
		}
		if unit.OwnerID != projection.ViewerPlayerID {
			continue
		}
		definition, exists := definitions[unit.TypeID]
		if !exists {
			return OwnedArmyObservation{}, fmt.Errorf("owned army public type missing")
		}
		if err := validateOwnedObservedHealthProfile(projection.Rules.NativeUnitHealthVersion, unit); err != nil {
			return OwnedArmyObservation{}, err
		}
		if err := validateOwnedArmyUnit(unit, definition); err != nil {
			return OwnedArmyObservation{}, err
		}
		if _, duplicate := own[unit.ID]; duplicate {
			return OwnedArmyObservation{}, fmt.Errorf("duplicate owned unit")
		}
		own[unit.ID] = unit
		ownOrder = append(ownOrder, unit)
	}
	cargo := make(map[string][]visibility.UnitProjection)
	groups := make(map[string]*observedOwnGroup)
	order := make([]string, 0)
	for _, unit := range ownOrder {
		if err := ctx.Err(); err != nil {
			return OwnedArmyObservation{}, err
		}
		if unit.TransportID != "" {
			carrier, exists := own[unit.TransportID]
			if !exists || carrier.ID == unit.ID || carrier.TransportID != "" || unit.ArmyID != "" || definitions[carrier.TypeID].TransportCapacity < 1 || unit.TileID != "" && unit.TileID != carrier.TileID {
				return OwnedArmyObservation{}, fmt.Errorf("owned transport graph is missing/cyclic/nested/inconsistent")
			}
			cargo[carrier.ID] = append(cargo[carrier.ID], unit)
			continue
		}
		if !unit.InSpace && !ownObservationID(unit.TileID) {
			return OwnedArmyObservation{}, fmt.Errorf("owned army current tile is unavailable")
		}
		key, kind, id := ownAgentKey(unit)
		group, exists := groups[key]
		if !exists {
			group = &observedOwnGroup{kind: kind, id: id, tile: unit.TileID, space: unit.InSpace}
			groups[key] = group
			order = append(order, key)
		} else if group.tile != unit.TileID || group.space != unit.InSpace {
			return OwnedArmyObservation{}, fmt.Errorf("owned army members have inconsistent positions")
		}
		group.members = append(group.members, unit)
	}
	orders, err := observedOwnOrders(ctx, projection, own, groups)
	if err != nil {
		return OwnedArmyObservation{}, err
	}
	result := OwnedArmyObservation{PlayerID: projection.ViewerPlayerID, Revision: projection.Revision, Turn: projection.Turn}
	for _, key := range order {
		observed, err := observeOwnGroup(ctx, key, *groups[key], cargo, definitions)
		if err != nil {
			return OwnedArmyObservation{}, err
		}
		observed.Agent.NeedsOrders = !orders[key]
		result.Agents = append(result.Agents, observed)
	}
	return result, nil
}
