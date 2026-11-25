package ai

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type ObservedForceSnapshot struct {
	Grid   retail.AnalysisGridConfig
	Forces []retail.AnalysisForce
}

// ObserveAnalysisForces has only the ordinary viewer DTO/public rules as input.
// Own contributors use native public-type attack/ranged/firepower plus authorized
// current HP; foreign contributors use labelled type/HP estimates, never private
// live counters. Unit::GetAttack is the record getter, not combat-context attack.
// This is the force producer, not a complete observer snapshot or active policy.
func ObserveAnalysisForces(ctx context.Context, projection visibility.Projection, resolution int) (ObservedForceSnapshot, error) {
	if ctx == nil {
		return ObservedForceSnapshot{}, fmt.Errorf("force producer requires context")
	}
	if err := ctx.Err(); err != nil {
		return ObservedForceSnapshot{}, err
	}
	if strings.TrimSpace(projection.ViewerPlayerID) == "" || projection.World == nil || projection.Rules == nil || len(projection.Units) > retail.MaxAnalysisGridCells || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Rules.Units) > retail.MaxAnalysisGridCells {
		return ObservedForceSnapshot{}, fmt.Errorf("observed force projection is incomplete")
	}
	world := projection.World
	config := retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: resolution, WrapX: world.WrapX, WrapY: world.WrapY}
	if err := retail.ValidateAnalysisGridConfig(config); err != nil {
		return ObservedForceSnapshot{}, err
	}
	tiles := make(map[string]visibility.TileProjection, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return ObservedForceSnapshot{}, err
		}
		if tile.ID == "" {
			return ObservedForceSnapshot{}, fmt.Errorf("invalid observed tile")
		}
		if _, exists := tiles[tile.ID]; exists {
			return ObservedForceSnapshot{}, fmt.Errorf("duplicate observed tile")
		}
		tiles[tile.ID] = tile
	}
	definitions := make(map[string]rules.RuntimeUnitDefinition, len(projection.Rules.Units))
	for _, definition := range projection.Rules.Units {
		if err := ctx.Err(); err != nil {
			return ObservedForceSnapshot{}, err
		}
		if definition.ID == "" {
			return ObservedForceSnapshot{}, fmt.Errorf("invalid public unit definition")
		}
		if _, exists := definitions[definition.ID]; exists {
			return ObservedForceSnapshot{}, fmt.Errorf("duplicate public unit definition")
		}
		definitions[definition.ID] = definition
	}
	units := make(map[string]visibility.UnitProjection, len(projection.Units))
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return ObservedForceSnapshot{}, err
		}
		if unit.ID == "" || unit.OwnerID == "" {
			return ObservedForceSnapshot{}, fmt.Errorf("invalid observed unit")
		}
		if _, exists := units[unit.ID]; exists {
			return ObservedForceSnapshot{}, fmt.Errorf("duplicate observed unit")
		}
		units[unit.ID] = unit
	}
	loaded := make(map[string]bool)
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return ObservedForceSnapshot{}, err
		}
		if unit.TransportID == "" {
			continue
		}
		carrier, exists := units[unit.TransportID]
		if !exists {
			if unit.OwnerID == projection.ViewerPlayerID {
				return ObservedForceSnapshot{}, fmt.Errorf("own transport observation is missing")
			}
			continue
		}
		if carrier.ID == unit.ID || carrier.TransportID != "" || carrier.OwnerID != unit.OwnerID {
			return ObservedForceSnapshot{}, fmt.Errorf("unsupported/cyclic observed transport graph")
		}
		loaded[carrier.ID] = true
	}
	snapshot := ObservedForceSnapshot{Grid: config}
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return ObservedForceSnapshot{}, err
		}
		own := unit.OwnerID == projection.ViewerPlayerID
		if own && unit.InSpace || loaded[unit.ID] {
			continue
		}
		located := unit
		if unit.TransportID != "" {
			if carrier, ok := units[unit.TransportID]; ok {
				if carrier.OwnerID == projection.ViewerPlayerID && carrier.InSpace {
					continue
				}
				located = carrier
			}
		}
		tile, exists := tiles[located.TileID]
		point, err := observedUnitPoint(projection, located, tile, exists)
		if err != nil {
			return ObservedForceSnapshot{}, err
		}
		x, y := point[0], point[1]
		definition, exists := definitions[unit.TypeID]
		if !exists {
			return ObservedForceSnapshot{}, fmt.Errorf("observed unit public type is unavailable")
		}
		attack, ranged, health, firepower := definition.Attack, definition.Ranged, definition.Health, definition.Firepower
		if own {
			// Preserve malformed-owner snapshot admission, but do not use transient
			// combat-context counters in source ArmyData::GetArmyStrength arithmetic.
			if unit.Attack < 0 || int64(unit.Attack) > math.MaxInt32 || unit.Ranged < 0 || int64(unit.Ranged) > math.MaxInt32 || unit.Firepower < 0 || int64(unit.Firepower) > math.MaxInt32 {
				return ObservedForceSnapshot{}, fmt.Errorf("invalid own force snapshot counters")
			}
			if err := validateOwnedObservedHealthProfile(projection.Rules.NativeUnitHealthVersion, unit); err != nil {
				return ObservedForceSnapshot{}, err
			}
			current, err := ownedObservedUnitHealth(unit)
			if err != nil {
				return ObservedForceSnapshot{}, err
			}
			health = int(current)
		}
		if attack < 0 || attack > math.MaxInt32 || ranged < 0 || ranged > math.MaxInt32 || health < 0 || health > math.MaxInt32 || (!own && health == 0) || firepower < 0 || firepower > math.MaxInt32 || definition.ProductionCost < 0 || definition.ProductionCost > math.MaxInt32 {
			return ObservedForceSnapshot{}, fmt.Errorf("invalid observed force statistics")
		}
		// Omitted zero firepower uses the same legacy default as ordinary combat.
		// This is a shared rules default, never a private AI strength bonus.
		firepower = max(1, firepower)
		attackStrength, err := observedStrength(attack, health, firepower)
		if err != nil {
			return ObservedForceSnapshot{}, err
		}
		rangedStrength, err := observedStrength(ranged, health, firepower)
		if err != nil {
			return ObservedForceSnapshot{}, err
		}
		if attackStrength > math.MaxInt32-rangedStrength {
			return ObservedForceSnapshot{}, fmt.Errorf("observed force threat exceeds source integer range")
		}
		snapshot.Forces = append(snapshot.Forces, retail.AnalysisForce{ID: unit.ID, OwnerID: unit.OwnerID, X: x, Y: y, Attack: attackStrength, Ranged: rangedStrength, Value: int64(definition.ProductionCost), Estimated: !own})
	}
	return snapshot, nil
}
func observerCoordinate(value, minimum, size int) (int, bool) {
	if size <= 0 || value < minimum {
		return 0, false
	}
	// Unsigned subtraction represents the mathematical nonnegative difference
	// even for negative legacy origins, without signed-overflow aliasing.
	offset := uint(value) - uint(minimum)
	if offset >= uint(size) {
		return 0, false
	}
	return int(offset), true
}
func observedStrength(attack, health, firepower int) (int64, error) {
	result := int64(attack)
	for _, factor := range []int{health, firepower} {
		if result != 0 && int64(factor) > math.MaxInt32/result {
			return 0, fmt.Errorf("observed force strength exceeds source integer range")
		}
		result *= int64(factor)
	}
	return result, nil
}

// A map-sharing grant discloses a current unit position, NOT the terrain or
// ownership at that position. Do not synthesize a visible tile to locate it.
func observedUnitPoint(p visibility.Projection, u visibility.UnitProjection, tile visibility.TileProjection, hasTile bool) ([2]int, error) {
	x, y := tile.X, tile.Y
	if intel := u.MapIntelligence; u.OwnerID != p.ViewerPlayerID && intel != nil {
		if p.Rules == nil || p.Rules.NativeMapSharingVersion != rules.NativeMapSharingVersion || intel.Version != rules.NativeMapSharingVersion || intel.GrantedTurn < 1 || intel.GrantedTurn > p.Turn || u.TransportID != "" || hasTile && (x != intel.X || y != intel.Y) {
			return [2]int{}, fmt.Errorf("invalid disclosed unit position")
		}
		x, y = intel.X, intel.Y
	} else if pos := u.DetectedPosition; pos != nil {
		if u.OwnerID == p.ViewerPlayerID || u.TransportID != "" || hasTile && (x != pos[0] || y != pos[1]) {
			return [2]int{}, fmt.Errorf("invalid detected unit position")
		}
		x, y = pos[0], pos[1]
	} else if !hasTile {
		return [2]int{}, fmt.Errorf("observed unit position is unavailable")
	}
	x, xok := observerCoordinate(x, p.World.MinX, p.World.Width)
	y, yok := observerCoordinate(y, p.World.MinY, p.World.Height)
	if !xok || !yok {
		return [2]int{}, fmt.Errorf("observed unit position is outside public geometry")
	}
	return [2]int{x, y}, nil
}
