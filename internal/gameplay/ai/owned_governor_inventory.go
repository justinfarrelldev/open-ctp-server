package ai

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const OwnedGovernorInventoryVersion = "ctp2-observed-own-governor-inventory-v1"
const MaxGovernorInventoryObjects = 1 << 20

// This is a current OWN physical census, not native city-list chronology, a
// global cell census, or a claim of player/city build eligibility. Snapshot-ID
// sorting is harmless for these commutative counts, never for city execution.
type OwnedGovernorInventory struct {
	Schema   string
	Identity ControllerIdentity
	Revision int64
	Turn     int
	Known    bool
	Owned    []retail.GovernorOwnedUnit
	Cities   []retail.GovernorCity
}

// ObserveOwnedGovernorInventory produces ComputeDesiredUnits's actual own army,
// unit-head and own-city garrison inputs. Cargo has left its independent native
// army (UnitData::SetIsInTransport); it is not counted a second time. Empty own
// cells are known empty rosters, NOT native GetArmyPtr()->Num() dereferences.
func ObserveOwnedGovernorInventory(ctx context.Context, input ControllerInput) (OwnedGovernorInventory, error) {
	var zero OwnedGovernorInventory
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	frame := OwnedGovernorInventory{Schema: OwnedGovernorInventoryVersion, Identity: input.Identity(), Revision: input.Projection.Revision, Turn: input.Projection.Turn}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 {
		return frame, nil
	}
	actors := 0
	for _, actor := range p.Players {
		if actor.ID == p.ViewerPlayerID {
			actors++
		}
	}
	if actors == 0 {
		return frame, nil
	}
	if actors != 1 {
		return zero, fmt.Errorf("duplicate governor observer identity")
	}
	if p.Revision < 0 || p.Turn < 0 || len(p.Units) > MaxGovernorInventoryObjects || len(p.Cities) > MaxGovernorInventoryObjects-len(p.Units) || len(p.Rules.Units) > MaxGovernorInventoryObjects {
		return zero, fmt.Errorf("invalid/unbounded own governor inventory")
	}
	types := make(map[string]string, len(p.Rules.Units))
	for _, unit := range p.Rules.Units {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		key := strings.ToLower(unit.ID)
		if !ownObservationID(unit.ID) || types[key] != "" {
			return zero, fmt.Errorf("invalid/duplicate governor unit catalog")
		}
		types[key] = unit.ID
	}
	own := make(map[string]visibility.UnitProjection)
	cities := make(map[string]bool)
	cityTiles := make(map[string]bool)
	byTile := make(map[string][]retail.GovernorOwnedUnit)
	owned := []retail.GovernorOwnedUnit{}
	for _, unit := range p.Units {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if unit.OwnerID != p.ViewerPlayerID {
			continue
		}
		if err := validateOwnedObservedHealthProfile(input.Projection.Rules.NativeUnitHealthVersion, unit); err != nil {
			return OwnedGovernorInventory{}, err
		}
		current, err := ownedObservedUnitHealth(unit)
		if err != nil {
			return OwnedGovernorInventory{}, err
		}
		if !ownObservationID(unit.ID) || own[unit.ID].ID != "" || types[strings.ToLower(unit.TypeID)] == "" || current <= 0 {
			return zero, fmt.Errorf("invalid/duplicate/untyped live owner governor unit")
		}
		// Orbit retains the actual army; it is owned inventory but not a city garrison.
		if unit.InSpace {
			if unit.TileID != "" || unit.TransportID != "" || !ownObservationID(unit.ArmyID) || !ownObservationID(unit.ReentryTileID) || unit.ReentryTurns < 0 {
				return frame, nil
			}
		} else if unit.TransportID == "" && !ownObservationID(unit.TileID) {
			return zero, fmt.Errorf("owner governor unit has no physical position")
		}
		own[unit.ID] = unit
	}
	for _, unit := range own {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if unit.TransportID != "" {
			parent, known := own[unit.TransportID]
			if !known || parent.ID == unit.ID || parent.TransportID != "" || parent.CargoCapacity < 1 || unit.TileID != "" && parent.TileID != unit.TileID || unit.ArmyID != "" {
				return zero, fmt.Errorf("invalid owner governor cargo membership")
			}
			continue
		}
		record := retail.GovernorOwnedUnit{ID: unit.ID, TypeID: types[strings.ToLower(unit.TypeID)]}
		owned = append(owned, record)
	}
	sort.Slice(owned, func(a, b int) bool { return owned[a].ID < owned[b].ID })
	// One stable roster sort also fixes each cell's order; no repeated sort or
	// per-city scan of the entire army population is necessary.
	for _, unit := range owned {
		tile := own[unit.ID].TileID
		byTile[tile] = append(byTile[tile], unit)
	}
	observed := []retail.GovernorCity{}
	for _, city := range p.Cities {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if city.OwnerID != p.ViewerPlayerID {
			continue
		}
		if city.Stale || city.Observed != p.Turn {
			return frame, nil
		}
		if !ownObservationID(city.ID) || cities[city.ID] || !ownObservationID(city.TileID) || cityTiles[city.TileID] {
			return zero, fmt.Errorf("invalid/duplicate owner governor city")
		}
		cities[city.ID] = true
		cityTiles[city.TileID] = true
		record := retail.GovernorCity{ID: city.ID, GarrisonUnitTypeIDs: []string{}}
		if len(city.Queue) > 0 {
			head := city.Queue[0]
			switch head.Kind {
			case engine.ProductionUnit:
				record.QueueUnitID = types[strings.ToLower(head.ID)]
				if record.QueueUnitID == "" {
					return zero, fmt.Errorf("owner governor unit head lacks catalog type")
				}
			case engine.ProductionBuilding, engine.ProductionWonder, engine.ProductionInfrastructure, engine.ProductionCapitalization:
			default:
				return zero, fmt.Errorf("unsupported owner governor head kind")
			}
		}
		for _, unit := range byTile[city.TileID] {
			record.GarrisonUnitTypeIDs = append(record.GarrisonUnitTypeIDs, unit.TypeID)
		}
		observed = append(observed, record)
	}
	sort.Slice(observed, func(a, b int) bool { return observed[a].ID < observed[b].ID })
	frame.Known = true
	frame.Owned = owned
	frame.Cities = observed
	return frame, ctx.Err()
}

// AssessObservedGovernorDemand replaces ad-hoc caller rosters and static policy
// with the fresh current own inventory and compiled active closure. An enabled
// native player-build profile additionally requires its actual owner quote;
// legacy explicit availability remains unchanged. Economy, city-limit and native
// freight/transport inputs remain explicit, not certified dynamic forecasts.
func AssessObservedGovernorDemand(ctx context.Context, input ControllerInput, policy *OriginalGovernorBuildPolicy, frame OwnedGovernorInventory, resources retail.GovernorDemandInput) (retail.GovernorDemand, bool, error) {
	fresh, err := ObserveOwnedGovernorInventory(ctx, input)
	if err != nil {
		return retail.GovernorDemand{}, false, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash || !reflect.DeepEqual(fresh, frame) {
		return retail.GovernorDemand{}, false, fmt.Errorf("foreign/stale/rebound own governor inventory/policy")
	}
	if !fresh.Known {
		return retail.GovernorDemand{}, false, nil
	}
	if len(resources.Units) != len(input.Projection.Rules.Units) {
		return retail.GovernorDemand{}, false, fmt.Errorf("incomplete source player unit build/freight frame")
	}
	provided := make(map[string]retail.GovernorUnit, len(resources.Units))
	for _, unit := range resources.Units {
		key := strings.ToLower(unit.ID)
		if !ownObservationID(unit.ID) || provided[key].ID != "" {
			return retail.GovernorDemand{}, false, fmt.Errorf("duplicate source player unit frame")
		}
		provided[key] = unit
	}
	sourcePolicy := policy.DemandPolicy()
	var actualBuild map[string]bool
	if input.Projection.Rules.UnitBuildPolicyVersion != "" {
		if input.Projection.Rules.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion {
			return retail.GovernorDemand{}, false, fmt.Errorf("unsupported source player build policy")
		}
		required := make(map[string]bool)
		for _, role := range sourcePolicy.Roles {
			for _, id := range role.Units {
				required[strings.ToLower(id)] = true
			}
		}
		var known bool
		actualBuild, known, err = observedPlayerUnitBuildability(ctx, input, required)
		if err != nil || !known {
			return retail.GovernorDemand{}, false, err
		}
	}
	units := make([]retail.GovernorUnit, 0, len(resources.Units))
	for _, definition := range input.Projection.Rules.Units {
		unit, known := provided[strings.ToLower(definition.ID)]
		if !known {
			return retail.GovernorDemand{}, false, fmt.Errorf("source unit build/freight frame lacks pinned type")
		}
		unit.ID = definition.ID
		unit.ShieldCost = int64(definition.ProductionCost)
		unit.ShieldHunger = int64(definition.ShieldHunger)
		if actualBuild != nil {
			unit.PlayerCanBuild = actualBuild[definition.ID]
		}
		units = append(units, unit)
	}
	resources.Units = units
	resources.Owned = fresh.Owned
	resources.Cities = fresh.Cities
	resources.Policy = sourcePolicy
	result, err := retail.ComputeUnitDemand(resources)
	return result, err == nil, err
}
