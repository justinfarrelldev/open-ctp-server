package engine

import (
	"fmt"
	"math"
)

const (
	cellCombatWidth     = 4
	cellCombatHeight    = 7
	cellCombatFront     = 0
	cellCombatRanged    = 1
	cellCombatAir       = 2
	cellCombatNoncombat = 3
)

type cellCombatKind uint8

const (
	cellGround cellCombatKind = iota
	cellNaval
	cellAir
	cellFlanker
	cellNoncombat
)

// Battle-local owned values only, not army membership/world/HP authority.
// The adapter will commit resulting HP through the selected canonical authority.
type cellCombatMember struct {
	id, armyID, ownerID                         string
	offense, defense, ranged, damage, armor, hp float64
	kind                                        cellCombatKind
	explodes                                    bool
	preferred, priority                         int
}

func (member *cellCombatMember) active() bool { return member != nil && member.hp > 0.001 }

type cellCombatField struct {
	slots   [cellCombatWidth][cellCombatHeight]*cellCombatMember
	offense bool
	members []cellCombatMember
}

func newCellCombatField(members []cellCombatMember, offense bool) (*cellCombatField, error) {
	if len(members) > cellCombatWidth*cellCombatHeight {
		return nil, fmt.Errorf("cell battle formation capacity exceeded")
	}
	field := &cellCombatField{offense: offense, members: append([]cellCombatMember(nil), members...)}
	ids := make(map[string]bool, len(members))
	for n := range field.members {
		member := &field.members[n]
		if member.id == "" || ids[member.id] || member.kind > cellNoncombat {
			return nil, fmt.Errorf("invalid cell battle member identity/type")
		}
		ids[member.id] = true
		for _, value := range []float64{member.offense, member.defense, member.ranged, member.damage, member.armor} {
			if value < 0 || value > math.MaxInt32 || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("invalid cell battle member statistics")
			}
		}
		// Effective battle HP is a double (base HP × readiness), not a
		// sint32 priority/statistic. Retain finite scaled values without narrowing.
		if member.armor <= 0 || member.hp <= 0.001 || math.IsNaN(member.hp) || math.IsInf(member.hp, 0) {
			return nil, fmt.Errorf("invalid cell battle member health/damage")
		}
		// Exact FillFrom ordering: column advances first, then row. Sorting follows.
		field.slots[n%cellCombatWidth][n/cellCombatWidth] = member
	}
	if err := field.sort(); err != nil {
		return nil, err
	}
	return field, nil
}

// CTP2Combat.cpp CombatField::Sort/InsertInPreferredCol. Inactive slots are
// tested BEFORE reading priority, excluding the original uninitialized read.
func (field *cellCombatField) sort() error {
	var sorted [cellCombatWidth][cellCombatHeight]*cellCombatMember
	for x := 0; x < cellCombatWidth; x++ {
		for y := 0; y < cellCombatHeight; y++ {
			unit := field.slots[x][y]
			if !unit.active() {
				continue
			}
			priority := 0.0
			switch {
			case unit.kind == cellAir:
				unit.preferred, priority = cellCombatAir, math.Trunc(unit.offense+unit.ranged)
			case unit.offense <= 0 && unit.defense <= 10 && unit.ranged <= 0:
				unit.preferred = cellCombatNoncombat
			default:
				primary := math.Trunc(unit.offense)
				if !field.offense {
					primary = math.Trunc(unit.defense)
				}
				if unit.ranged > primary {
					unit.preferred, priority = cellCombatRanged, math.Trunc(unit.ranged*2+primary)
				} else {
					unit.preferred, priority = cellCombatFront, primary
				}
			}
			if unit.kind != cellFlanker {
				priority += 10000
			}
			// Check BEFORE conversion, including on32-bit Go builds.
			if priority > math.MaxInt32 {
				return fmt.Errorf("cell battle source priority overflow")
			}
			unit.priority = int(priority)
			placed := false
			for offset := 0; offset < cellCombatWidth && !placed; offset++ {
				column := (unit.preferred + offset) % cellCombatWidth
				available := false
				for _, occupant := range sorted[column] {
					if !occupant.active() {
						available = true
						break
					}
				}
				if !available {
					continue
				}
				for row, occupant := range sorted[column] {
					if !occupant.active() || unit.priority > occupant.priority {
						for n := cellCombatHeight - 1; n > row; n-- {
							sorted[column][n] = sorted[column][n-1]
						}
						sorted[column][row] = unit
						placed = true
						break
					}
				}
			}
			if !placed {
				return fmt.Errorf("cell battle formation capacity exceeded")
			}
		}
	}
	for x := 0; x < cellCombatWidth; x++ {
		for y := 0; y < cellCombatHeight; y++ {
			row := cellCombatHeight / 2
			if y&1 != 0 {
				row += (y + 1) / 2
			} else {
				row -= (y + 1) / 2
			}
			field.slots[x][row] = sorted[x][y]
		}
	}
	return nil
}

// Exclude CTP-COMBAT-001: the release checks row again inside the candidate
// loop (an unconditional no-op). Inspect candidate occupancy on BOTH sides.
func (field *cellCombatField) findOpponents(opposite *cellCombatField) {
	for row := 0; row < cellCombatHeight; row++ {
		if !field.slots[cellCombatFront][row].active() || opposite.slots[cellCombatFront][row].active() {
			continue
		}
		for candidate := 0; candidate < cellCombatHeight; candidate++ {
			if field.slots[cellCombatFront][candidate].active() || !opposite.slots[cellCombatFront][candidate].active() {
				continue
			}
			field.slots[cellCombatFront][candidate] = field.slots[cellCombatFront][row]
			field.slots[cellCombatFront][row] = nil
			break
		}
	}
}
