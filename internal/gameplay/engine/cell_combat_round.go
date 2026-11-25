package engine

import (
	"context"
	"fmt"
	"math"
)

const cellCombatDeathThreshold = 0.99999

// Fully bound directional UnitData::GetOffense/GetDefense inputs. The adapter
// must prepare these before any RNG; the resolver calls no rule/script provider.
type cellCombatPair struct {
	offense, defense                float64
	meleeThreshold, rangedThreshold int
}
type cellCombatBattle struct {
	attackers, defenders *cellCombatField
	pairs                map[[2]string]cellCombatPair
	dead                 []string
	rounds               int
	retreated, stalemate bool
	trace                *cellCombatTrace
}

func newCellCombatBattle(attackers, defenders []cellCombatMember, pairs map[[2]string]cellCombatPair) (*cellCombatBattle, error) {
	if len(attackers) == 0 || len(defenders) == 0 {
		return nil, fmt.Errorf("cell battle requires both forces")
	}
	a, err := newCellCombatField(attackers, true)
	if err != nil {
		return nil, err
	}
	d, err := newCellCombatField(defenders, false)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, side := range [][]cellCombatMember{attackers, defenders} {
		for _, unit := range side {
			if ids[unit.id] {
				return nil, fmt.Errorf("duplicate cell battle identity")
			}
			ids[unit.id] = true
		}
	}
	battle := &cellCombatBattle{attackers: a, defenders: d, pairs: make(map[[2]string]cellCombatPair, len(attackers)*len(defenders)*2)}
	for _, side := range [][2][]cellCombatMember{{attackers, defenders}, {defenders, attackers}} {
		for _, attacker := range side[0] {
			for _, defender := range side[1] {
				key := [2]string{attacker.id, defender.id}
				pair, known := pairs[key]
				if !known || !finiteCellCombatValue(pair.offense) || !finiteCellCombatValue(pair.defense) {
					return nil, fmt.Errorf("cell battle directional statistics unavailable")
				}
				damage := attacker.damage / defender.armor
				if math.IsNaN(damage) || math.IsInf(damage, 0) {
					return nil, fmt.Errorf("cell battle damage overflow")
				}
				if attacker.offense > 0.001 && pair.offense+pair.defense <= 0 {
					return nil, fmt.Errorf("undefined cell battle melee probability")
				}
				pair.meleeThreshold = cellCombatThreshold(pair.offense, pair.defense)
				pair.rangedThreshold = cellCombatThreshold(attacker.ranged, pair.defense)
				battle.pairs[key] = pair
			}
		}
	}
	balanceCellCombatFields(a, d)
	return battle, nil
}
func finiteCellCombatValue(value float64) bool {
	return value >= 0 && value <= math.MaxInt32 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
func cellCombatThreshold(attack, defense float64) int {
	if attack <= 0 {
		return 0
	}
	return int(attack / (attack + defense) * 1000.0)
}
func (battle *cellCombatBattle) done() bool {
	return battle.attackers.numAlive() == 0 || battle.defenders.numAlive() == 0 || battle.retreated || battle.stalemate
}

// On error, the caller must discard this private trial AND its owned RNG trial.
// No member pointer or HP here aliases the canonical units.
func (battle *cellCombatBattle) resolve(ctx context.Context, next func(int) (int, error)) error {
	if ctx == nil || next == nil {
		return fmt.Errorf("cell battle requires context and random source")
	}
	for !battle.done() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := battle.resolveRound(func(bound int) (int, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			return next(bound)
		}, false); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (battle *cellCombatBattle) resolveRound(next func(int) (int, error), retreat bool) (bool, error) {
	if battle.done() {
		return true, nil
	}
	if next == nil {
		return false, fmt.Errorf("cell battle requires random source")
	}
	attempted, damaging := false, false
	deathsBefore := len(battle.dead)
	// CTP2Combat::ResolveOneRound: both ranged phases BEFORE both melee phases.
	for _, phase := range []struct {
		attackers, defenders *cellCombatField
		ranged, skip         bool
	}{
		{battle.attackers, battle.defenders, true, retreat},
		{battle.defenders, battle.attackers, true, false},
		{battle.attackers, battle.defenders, false, retreat},
		{battle.defenders, battle.attackers, false, false},
	} {
		if phase.skip {
			continue
		}
		start, end := 0, 1
		if phase.ranged {
			start, end = 1, cellCombatWidth
		}
		for x := start; x < end; x++ {
			for row := 0; row < cellCombatHeight; row++ {
				attacker := phase.attackers.slots[x][row]
				if !attacker.active() || phase.ranged && attacker.ranged <= 0.001 || !phase.ranged && attacker.offense <= 0.001 {
					continue
				}
				var defender *cellCombatMember
				if phase.ranged {
					defender = phase.defenders.rangedTarget(row)
				} else {
					defender = phase.defenders.meleeTarget(row, attacker.kind == cellFlanker)
				}
				if defender == nil {
					continue
				}
				attempted = true
				if err := battle.recordAttack(attacker); err != nil {
					return false, err
				}
				threshold := battle.threshold(attacker, defender, phase.ranged)
				damage := attacker.damage / defender.armor
				if threshold > 0 && cellCombatDamageCanProgress(attacker, defender) {
					damaging = true
				}
				roll, err := next(1000)
				if err != nil {
					return false, err
				}
				if roll < 0 || roll >= 1000 {
					return false, fmt.Errorf("cell battle random result outside bound")
				}
				if roll < threshold && damage > 0 {
					defender.hp -= damage
					if defender.hp < cellCombatDeathThreshold {
						defender.hp = 0
						battle.dead = append(battle.dead, defender.id)
					}
					if err := battle.recordHit(defender); err != nil {
						return false, err
					}
				}
			}
		}
	}
	balanceCellCombatFields(battle.attackers, battle.defenders)
	battle.attackers.move()
	battle.defenders.move()
	battle.rounds++
	battle.retreated = retreat
	// Preserve release no-attempt termination. Additionally exclude guaranteed
	// nontermination when every attempt has quantized chance0 / no representable
	// damage, including the next placement. Never impose an arbitrary round cap.
	battle.stalemate = !attempted || !damaging && !battle.hasDamagingStrike()
	if err := battle.recordPlacement(); err != nil {
		return false, err
	}
	battle.finishPresentationRound(len(battle.dead) != deathsBefore)
	return battle.done(), nil
}
func (battle *cellCombatBattle) threshold(attacker, defender *cellCombatMember, ranged bool) int {
	pair := battle.pairs[[2]string{attacker.id, defender.id}]
	if ranged {
		return pair.rangedThreshold
	}
	return pair.meleeThreshold
}

// The release's post-hit death cutoff can itself make progress below1HP,
// even if a tiny positive subtraction is not representable. Do not turn an
// ordinary miss against such a unit into a false stalemate.
func cellCombatDamageCanProgress(attacker, defender *cellCombatMember) bool {
	damage := attacker.damage / defender.armor
	return damage > 0 && (defender.hp-damage < defender.hp || defender.hp < cellCombatDeathThreshold)
}

func (battle *cellCombatBattle) hasDamagingStrike() bool {
	for _, side := range [][2]*cellCombatField{{battle.attackers, battle.defenders}, {battle.defenders, battle.attackers}} {
		for x := 0; x < cellCombatWidth; x++ {
			for row := 0; row < cellCombatHeight; row++ {
				attacker := side[0].slots[x][row]
				if !attacker.active() {
					continue
				}
				ranged := x != 0
				if ranged && attacker.ranged <= 0.001 || !ranged && attacker.offense <= 0.001 {
					continue
				}
				var defender *cellCombatMember
				if ranged {
					defender = side[1].rangedTarget(row)
				} else {
					defender = side[1].meleeTarget(row, attacker.kind == cellFlanker)
				}
				if defender != nil && battle.threshold(attacker, defender, ranged) > 0 && cellCombatDamageCanProgress(attacker, defender) {
					return true
				}
			}
		}
	}
	return false
}
