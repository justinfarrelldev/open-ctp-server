package engine

// Source: CTP2Combat.cpp CombatField target selection, FillHoles, Move and
// CTP2Combat::Balance. These operate on private formation slots only.
func (field *cellCombatField) rangedTarget(row int) *cellCombatMember {
	for x := 0; x < cellCombatWidth; x++ {
		for delta := 0; delta < cellCombatHeight; delta++ {
			if row+delta < cellCombatHeight && field.slots[x][row+delta].active() {
				return field.slots[x][row+delta]
			}
			if delta != 0 && row-delta >= 0 && field.slots[x][row-delta].active() {
				return field.slots[x][row-delta]
			}
		}
	}
	return nil
}
func (field *cellCombatField) meleeTarget(row int, flanker bool) *cellCombatMember {
	if field.slots[0][row].active() {
		return field.slots[0][row]
	}
	if flanker {
		for delta := 1; delta < cellCombatHeight; delta++ {
			if row+delta < cellCombatHeight && field.slots[0][row+delta].active() {
				return field.slots[0][row+delta]
			}
			if row-delta >= 0 && field.slots[0][row-delta].active() {
				return field.slots[0][row-delta]
			}
		}
	}
	return nil
}
func (field *cellCombatField) countColumn(column int) int {
	count := 0
	for _, unit := range field.slots[column] {
		if unit.active() {
			count++
		}
	}
	return count
}
func (field *cellCombatField) numAlive() int {
	count := 0
	for x := 0; x < cellCombatWidth; x++ {
		count += field.countColumn(x)
	}
	return count
}
func (field *cellCombatField) moveRowForward(row int) {
	for x := 1; x < cellCombatWidth; x++ {
		if unit := field.slots[x][row]; unit.active() && unit.kind != cellNoncombat {
			field.slots[0][row] = unit
			field.slots[x][row] = nil
			return
		}
	}
}
func (field *cellCombatField) moveUnitsToFront(count int) {
	center := cellCombatHeight / 2
	for delta := 0; delta <= center && count > 0; delta++ {
		if !field.slots[0][center+delta].active() {
			field.moveRowForward(center + delta)
			if field.slots[0][center+delta].active() {
				count--
			}
		}
		if delta != 0 && count > 0 && !field.slots[0][center-delta].active() {
			field.moveRowForward(center - delta)
			if field.slots[0][center-delta].active() {
				count--
			}
		}
	}
}
func (field *cellCombatField) fillHoles() {
	center := cellCombatHeight / 2
	for x := 0; x < cellCombatWidth; x++ {
		if !field.slots[x][center].active() {
			plusOffense, minusOffense := -1.0, -1.0
			plusDelta, minusDelta := 0, 0
			for row := center + 1; row < cellCombatHeight; row++ {
				plusDelta++
				if unit := field.slots[x][row]; unit.active() {
					plusOffense = unit.offense
					break
				}
			}
			for row := center - 1; row >= 0; row-- {
				minusDelta++
				if unit := field.slots[x][row]; unit.active() {
					minusOffense = unit.offense
					break
				}
			}
			if plusOffense >= 0 || minusOffense >= 0 {
				if plusOffense > minusOffense {
					for row := center + plusDelta; row < cellCombatHeight; row++ {
						field.slots[x][row-plusDelta] = field.slots[x][row]
						field.slots[x][row] = nil
					}
				} else {
					for row := center - minusDelta; row >= 0; row-- {
						field.slots[x][row+minusDelta] = field.slots[x][row]
						field.slots[x][row] = nil
					}
				}
			}
		}
		// Preserve source one-position shifts, not a new total-column sort. Their
		// relative order affects subsequent targets and RNG consumption.
		for delta := 1; delta <= center; delta++ {
			if !field.slots[x][center+delta].active() {
				for row := center + delta + 1; row < cellCombatHeight; row++ {
					field.slots[x][row-1] = field.slots[x][row]
					field.slots[x][row] = nil
				}
			}
			if !field.slots[x][center-delta].active() {
				for row := center - delta - 1; row >= 0; row-- {
					field.slots[x][row+1] = field.slots[x][row]
					field.slots[x][row] = nil
				}
			}
		}
	}
}
func balanceCellCombatFields(attackers, defenders *cellCombatField) {
	attackers.fillHoles()
	defenders.fillHoles()
	attackFront, defendFront := attackers.countColumn(0), defenders.countColumn(0)
	if attackFront < defendFront {
		defenders.findOpponents(attackers)
		attackers.moveUnitsToFront(defendFront - attackFront)
	} else if defendFront < attackFront {
		attackers.findOpponents(defenders)
		defenders.moveUnitsToFront(attackFront - defendFront)
	}
	attackFront, defendFront = attackers.countColumn(0), defenders.countColumn(0)
	if attackFront < defendFront {
		defenders.findOpponents(attackers)
	} else {
		attackers.findOpponents(defenders)
	}
	attackers.fillHoles()
	defenders.fillHoles()
}
func (field *cellCombatField) move() {
	for x := 1; x < cellCombatWidth; x++ {
		for row := 0; row < cellCombatHeight; row++ {
			if !field.slots[x][row].active() || field.slots[0][row].active() {
				continue
			}
			for target := 0; target < cellCombatHeight; target++ {
				if field.slots[x][target].active() || !field.slots[0][target].active() {
					continue
				}
				field.slots[x][target] = field.slots[x][row]
				field.slots[x][row] = nil
				break
			}
		}
	}
	for row := 0; row < cellCombatHeight; row++ {
		var next [cellCombatWidth]*cellCombatMember
		count := 0
		for x := 0; x < cellCombatWidth; x++ {
			if unit := field.slots[x][row]; unit.active() {
				next[count] = unit
				count++
			}
		}
		for x := 0; x < cellCombatWidth; x++ {
			field.slots[x][row] = next[x]
		}
	}
}
