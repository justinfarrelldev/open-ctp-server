package engine

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const CellCombatVersion = "ctp2-cell-combat-v1"

var errCellCombatUnavailable = errors.New("combat target is unavailable")

// CellCombatAction returns an owned executable cell payload for this immutable
// inspection snapshot. It only checks admission and binds a PRIVATE battlefield:
// no repair, war, source history, ID factory, RNG or canonical HP is published.
// Hidden defender identities never enter the returned payload.
func (i *Inspector) CellCombatAction(ctx context.Context, actor, army, unit, tile string) json.RawMessage {
	if i == nil || ctx == nil || ctx.Err() != nil {
		return nil
	}
	p := combatPayload{Version: CellCombatVersion, AttackerArmyID: army, AttackerUnitID: unit, TargetTileID: tile}
	if i.runtime == nil || i.runtime.NativeUnitHealthVersion == "" {
		if validateLegacyCellCombatAdmission(&i.state, LegacyCellCombatAdmissionVersion) != nil {
			return nil
		}
		p.AdmissionVersion = LegacyCellCombatAdmissionVersion
	}
	command := Command{ActorPlayerID: actor}
	if activeActor(i.state, actor) != nil {
		return nil
	}
	target, err := prepareCellCombatTarget(&i.state, command, p, i.runtime)
	if err != nil {
		return nil
	}
	// Unadmitted integer HP is a valid explicit legacy admission INPUT, not yet
	// an exact authority. Bind a private value copy to verify round preconditions.
	trial := *target
	trial.attackerUnits = cellCombatQuoteUnits(target.attackerUnits, p.AdmissionVersion != "")
	trial.defenderUnits = cellCombatQuoteUnits(target.defenderUnits, p.AdmissionVersion != "")
	if _, _, err := bindCellCombatBattle(i.state, &trial, i.runtime); err != nil || ctx.Err() != nil {
		return nil
	}
	if err := nativeCellCombatVisionInputs(i.state, &trial, i.runtime); err != nil {
		return nil
	}
	if err := nativeCellCombatBodyInputs(i.state, &trial, i.runtime); err != nil {
		return nil
	}
	if _, err := cellAssaultBuildings(i.state, tile, i.runtime); err != nil {
		return nil
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	return raw
}

func cellCombatQuoteUnits(units []*Unit, legacyInput bool) []*Unit {
	owned := make([]Unit, len(units))
	result := make([]*Unit, len(units))
	for n, u := range units {
		owned[n] = *u
		if legacyInput && u.NativeHealth == nil && u.ExactHealth == nil {
			owned[n].ExactHealth = &LegacyExactUnitHealth{Version: LegacyCellHealthVersion, Current: float64(u.Health)}
		}
		result[n] = &owned[n]
	}
	return result
}

// This is read-only policy/target binding, including for deferred modes. It does
// not repair, mint, declare war, reveal hidden identities or draw randomness.
func prepareCellCombatTarget(state *State, command Command, p combatPayload, prepared ...*rules.RuntimeRules) (*preparedArmyCombatTarget, error) {
	var runtime *rules.RuntimeRules
	if len(prepared) > 1 {
		return nil, errCellCombatUnavailable
	}
	if len(prepared) == 1 {
		runtime = prepared[0]
	}
	if p.Version != CellCombatVersion || p.TargetTileID == "" || p.DefenderArmyID != "" || (p.AttackerArmyID == "") == (p.AttackerUnitID == "") || p.AdmissionVersion != "" && p.AdmissionVersion != LegacyCellCombatAdmissionVersion {
		return nil, errCellCombatUnavailable
	}
	var army *Army
	var members []*Unit
	if p.AttackerArmyID != "" {
		var found bool
		army, found = armyByID(state, p.AttackerArmyID)
		if !found || army.OwnerID != command.ActorPlayerID {
			return nil, errCellCombatUnavailable
		}
		for _, id := range army.UnitIDs {
			unit, ok := unitByID(*state, id)
			if !ok {
				return nil, errCellCombatUnavailable
			}
			members = append(members, unit)
		}
	} else {
		unit, ok := unitByID(*state, p.AttackerUnitID)
		if !ok || unit.OwnerID != command.ActorPlayerID {
			return nil, errCellCombatUnavailable
		}
		if unit.ArmyID != "" {
			if unit.ArmyID != legacyCellArmyID(unit.ID) {
				return nil, errCellCombatUnavailable
			}
			army, ok = armyByID(state, unit.ArmyID)
			if !ok || len(army.UnitIDs) != 1 || army.UnitIDs[0] != unit.ID {
				return nil, errCellCombatUnavailable
			}
		} else {
			if p.AdmissionVersion != LegacyCellCombatAdmissionVersion {
				return nil, errCellCombatUnavailable
			}
			army = &Army{OwnerID: unit.OwnerID, UnitIDs: []string{unit.ID}}
		}
		members = []*Unit{unit}
	}
	if len(members) == 0 || !combatCurrentlyVisible(*state, command.ActorPlayerID, p.TargetTileID) {
		return nil, errCellCombatUnavailable
	}
	origin := members[0].TileID
	if origin == "" || !adjacentTiles(*state, origin, p.TargetTileID) {
		return nil, errCellCombatUnavailable
	}
	for _, unit := range members {
		if unit.OwnerID != command.ActorPlayerID || unit.TileID != origin || unit.TransportID != "" || unit.InSpace || unitCurrentHealth(*unit) <= 0 || unit.Movement <= 0 {
			return nil, errCellCombatUnavailable
		}
	}
	defenders := make([]*Unit, 0)
	visibleEnemy := false
	owner := ""
	visible := map[string]bool{p.TargetTileID: true}
	for n := range state.Units {
		unit := &state.Units[n]
		if unit.OwnerID == command.ActorPlayerID || unit.TileID != p.TargetTileID || unit.TransportID != "" || unit.InSpace || unitCurrentHealth(*unit) <= 0 {
			continue
		}
		// Source cells have one defending owner. Do not silently attack a neutral
		// third party or truncate a mixed-owner legacy cell into a weaker force.
		if owner != "" && owner != unit.OwnerID {
			return nil, errCellCombatUnavailable
		}
		owner = unit.OwnerID
		defenders = append(defenders, unit)
		if MovementUnitVisible(*state, command.ActorPlayerID, visible, *unit) {
			visibleEnemy = true
		}
	}
	if len(defenders) == 0 || !visibleEnemy || !cellCanArmyFight(*state, runtime, members, defenders) || barbarianAttackBlocked(*state, command.ActorPlayerID, owner) {
		return nil, errCellCombatUnavailable
	}
	if army.MemberOrderVersion == "" {
		sort.Slice(members, func(i, j int) bool { return members[i].ID < members[j].ID })
	}
	if state.NativePhysicalOrder != nil {
		ids, err := SourceCellUnitRoster(*state, p.TargetTileID)
		if err != nil {
			return nil, errCellCombatUnavailable
		}
		byID := map[string]*Unit{}
		for _, unit := range defenders {
			byID[unit.ID] = unit
		}
		ordered := make([]*Unit, 0, len(defenders))
		for _, id := range ids {
			if unit := byID[id]; unit != nil {
				ordered = append(ordered, unit)
			}
		}
		if len(ordered) != len(defenders) {
			return nil, errCellCombatUnavailable
		}
		defenders = ordered
	} else {
		sort.Slice(defenders, func(i, j int) bool { return defenders[i].ID < defenders[j].ID })
	}
	return &preparedArmyCombatTarget{attackers: army, attackerUnits: members, defenderUnits: defenders, tileID: p.TargetTileID, defenderOwner: owner}, nil
}

// Compatibility can retain its historical rules only when the named army IS
// the complete eligible force. Never let an old client cherry-pick a weaker army
// or bypass independent/hidden defenders; loading does not silently migrate HP.
func legacyCombatCoversCell(state State, attacker, tile string, selected []*Unit) bool {
	ids := make(map[string]bool, len(selected))
	for _, u := range selected {
		ids[u.ID] = true
	}
	for _, u := range state.Units {
		if u.OwnerID != attacker && u.TileID == tile && u.TransportID == "" && !u.InSpace && unitCurrentHealth(u) > 0 && !ids[u.ID] {
			return false
		}
	}
	return len(selected) > 0
}

func cellCombatScale(state State, unit Unit, runtime *rules.RuntimeRules) (float64, error) {
	if unit.NativeHealth != nil {
		if runtime == nil {
			return 0, errCellCombatUnavailable
		}
		definition, ok := runtime.Unit(unit.TypeID)
		if !ok || definition.NativeHealth == nil {
			return 0, errCellCombatUnavailable
		}
		if definition.NativeHealth.SpecialForces {
			return 1, nil
		}
		professional, err := sourceUnitProfessionalValue(unit)
		if err != nil {
			return 0, err
		}
		if professional {
			return 1, nil
		}
		scale, err := SourceReadinessHPModifier(state, unit.OwnerID)
		if err != nil {
			return 0, err
		}
		return scale, nil
	}
	if !validLegacyUnitHealth(unit) {
		return 0, errCellCombatUnavailable
	}
	if unit.IsProfessional || unit.IsSpecialForces {
		return 1, nil
	}
	return float64(readinessHPModifierCentis(state, unit.OwnerID)) / 100, nil
}
func cellCombatKindForUnit(unit Unit) (cellCombatKind, error) {
	if unit.Attack < 1 && unit.Defense < 1 && unit.Ranged < 1 {
		return cellNoncombat, nil
	}
	switch unit.Domain {
	case DomainAir:
		return cellAir, nil
	case DomainSea:
		return cellNaval, nil
	case "", DomainLand, DomainAmphibious:
		if hasEffect(unit.Effects, EffectIsFlanker) {
			return cellFlanker, nil
		}
		return cellGround, nil
	}
	return 0, errCellCombatUnavailable
}

// Overrun eligibility is NOT CombatUnit's tactical kind. In particular imported
// civilians/specialists have defense10, remain ground/naval in mixed fields, and
// prefer the rear column under the original independent placement rule.
func cellCombatUnitCanBeOverrun(unit Unit, runtime *rules.RuntimeRules) bool {
	if unit.Attack > 0 || unit.Ranged > 0 || unit.CargoCapacity > 0 || hasEffect(unit.Effects, EffectIsTrader) || hasEffect(unit.Effects, EffectHasPopAndCanBuild) {
		return false
	}
	if runtime != nil {
		if definition, ok := runtime.Unit(unit.TypeID); ok {
			if eligible, known := definition.CellNoncombatOverrun(); known {
				return eligible
			}
		}
	}
	// Preserve only the pre-existing unprofiled, genuinely zero-stat compatibility
	// case. A pinned military class cannot fall back merely because melee is0.
	return unit.Attack < 1 && unit.Defense < 1 && unit.Ranged < 1
}

func cellCombatDefendersCanBeOverrun(units []*Unit, runtime *rules.RuntimeRules) bool {
	if len(units) == 0 {
		return false
	}
	for _, unit := range units {
		if !cellCombatUnitCanBeOverrun(*unit, runtime) {
			return false
		}
	}
	return true
}

func bindCellCombatBattle(state State, target *preparedArmyCombatTarget, runtime *rules.RuntimeRules) (*cellCombatBattle, map[string]float64, error) {
	scales := map[string]float64{}
	var statsByID map[string]cellFieldStats
	// Genuine overruns do not construct tactical rounds. Keep their existing
	// admission boundary without demanding unused selected formation metadata.
	fieldRequired := !cellCombatDefendersCanBeOverrun(target.defenderUnits, runtime)
	sourceTactical := fieldRequired && cellTacticalClassSelected(runtime)
	sourceCached := fieldRequired && runtime != nil && runtime.CachedBattleStatsVersion != ""
	sourcePair := fieldRequired && runtime != nil && runtime.PairBattleStatsVersion != ""
	if sourcePair && (runtime.PairBattleStatsVersion != rules.PairBattleStatsVersion || runtime.CachedBattleStatsVersion != rules.CachedBattleStatsVersion || !cellPositionDefenseSelected(runtime) || runtime.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(runtime.CombatModifierAbsence) != nil) {
		return nil, nil, errCellCombatUnavailable
	}
	if sourcePair {
		statsByID = make(map[string]cellFieldStats, len(target.attackerUnits)+len(target.defenderUnits))
	}
	build := func(units []*Unit) ([]cellCombatMember, error) {
		result := make([]cellCombatMember, 0, len(units))
		for _, unit := range units {
			var kind cellCombatKind
			var err error
			if sourceTactical {
				kind, err = cellPinnedTacticalKind(*unit, runtime)
			} else {
				kind, err = cellCombatKindForUnit(*unit)
			}
			if err != nil {
				return nil, err
			}
			scale, err := cellCombatScale(state, *unit, runtime)
			if err != nil || scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
				return nil, errCellCombatUnavailable
			}
			scales[unit.ID] = scale
			stats, err := cellUnitFieldStats(*unit, runtime, sourceCached)
			if err != nil {
				return nil, err
			}
			if sourcePair {
				statsByID[unit.ID] = stats
			}
			result = append(result, cellCombatMember{id: unit.ID, ownerID: unit.OwnerID, armyID: unit.ArmyID, offense: stats.offense, defense: stats.defense, ranged: stats.ranged, damage: stats.damage, armor: stats.armor, hp: unitCurrentHealth(*unit) * scale, kind: kind, explodes: hasEffect(unit.Effects, EffectExplodes)})
		}
		return result, nil
	}
	attackers, err := build(target.attackerUnits)
	if err != nil {
		return nil, nil, err
	}
	if sourcePair {
		positive := false
		for _, member := range attackers {
			if member.offense > 0 {
				positive = true
				break
			}
		}
		if !positive {
			return nil, nil, errCellCombatUnavailable
		}
	}
	defenders, err := build(target.defenderUnits)
	if err != nil {
		return nil, nil, err
	}
	pairs := map[[2]string]cellCombatPair{}
	// A civilian overrun has no field strikes; do not demand unused tactical
	// city coefficients. The current eligibility is rechecked after callbacks.
	sourceCityOffense := fieldRequired && cellCityOffenseSelected(runtime)
	sourceCityDefense := fieldRequired && cellCityDefenseSelected(runtime)
	sourceMounted := fieldRequired && cellMountedDefenseSelected(runtime)
	sourceAir := fieldRequired && cellAirDefenseSelected(runtime)
	sourcePosition := fieldRequired && cellPositionDefenseSelected(runtime)
	if sourcePair {
		for _, units := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
			for _, unit := range units {
				if _, known := cityByTile(state, unit.TileID); known && (!sourceCityOffense || !sourceCityDefense) {
					return nil, nil, errCellCombatUnavailable
				}
			}
		}
	}
	var positionByTile map[string]cellPositionFacts
	if sourcePosition {
		positionByTile, err = prepareCellPositionFacts(state, runtime, target.attackerUnits, target.defenderUnits)
		if err != nil {
			return nil, nil, errCellCombatUnavailable
		}
	}
	var cityBuildingsByTile map[string][]rules.RuntimeProduction
	var cityOffenseBonuses map[cellCityOffenseKey]float64
	var cityDefenseByTile map[string]rules.CityDefenseComponents
	if sourceCityOffense || sourceCityDefense {
		cityBuildingsByTile, err = prepareCellCombatBuildings(state, runtime, target.attackerUnits, target.defenderUnits)
		if err != nil {
			return nil, nil, errCellCombatUnavailable
		}
	}
	if sourceCityOffense {
		cityOffenseBonuses = make(map[cellCityOffenseKey]float64)
	}
	if sourceCityDefense {
		cityDefenseByTile, err = prepareCellCityDefense(state, runtime, cityBuildingsByTile)
		if err != nil {
			return nil, nil, errCellCombatUnavailable
		}
	}
	sourcePairs := cellSourcePairContext{positions: positionByTile, buildings: cityBuildingsByTile, offenseBonuses: cityOffenseBonuses, cityDefense: cityDefenseByTile}
	for _, side := range [][2][]*Unit{{target.attackerUnits, target.defenderUnits}, {target.defenderUnits, target.attackerUnits}} {
		for _, a := range side[0] {
			for _, d := range side[1] {
				if sourcePair {
					pair, err := sourcePairs.pair(state, runtime, *a, *d, statsByID[a.ID], statsByID[d.ID])
					if err != nil {
						return nil, nil, errCellCombatUnavailable
					}
					pairs[[2]string{a.ID, d.ID}] = pair
					continue
				}
				offense := float64(a.Attack) + float64(cellCombatAttackModifier(state, runtime, *a, *d))
				if sourceCityOffense {
					var err error
					offense, err = cellSourceCityOffense(state, runtime, *a, *d, cityBuildingsByTile, cityOffenseBonuses)
					if err != nil {
						return nil, nil, errCellCombatUnavailable
					}
				}
				defense := float64(d.Defense) + float64(combatDefenseModifierWithPolicies(state, runtime, *d, *a, combatDefenseParts{city: true, mounted: !sourceMounted, air: !sourceAir, position: true}))
				if sourcePosition {
					cityBonus := 0.0
					if components, known := cityDefenseByTile[d.TileID]; known {
						cityBonus, err = cellSourceCityDefenseBonus(state, runtime, *a, components)
						if err != nil {
							return nil, nil, errCellCombatUnavailable
						}
					} else if _, hasCity := cityByTile(state, d.TileID); hasCity {
						return nil, nil, errCellCombatUnavailable
					}
					defense, err = cellSourcePositionDefense(runtime, *d, cityBonus, positionByTile[d.TileID])
					if err != nil {
						return nil, nil, errCellCombatUnavailable
					}
					defense += float64(combatDefenseModifierWithPolicies(state, runtime, *d, *a, combatDefenseParts{mounted: !sourceMounted, air: !sourceAir}))
				} else if sourceCityDefense {
					defense, err = cellSourceCityDefense(state, runtime, *d, *a, cityDefenseByTile, combatDefenseParts{mounted: !sourceMounted, air: !sourceAir, position: true})
					if err != nil {
						return nil, nil, errCellCombatUnavailable
					}
				}
				if sourceMounted {
					bonus, err := cellMountedDefenseBonus(runtime, *d, *a)
					if err != nil {
						return nil, nil, err
					}
					defense += bonus
				}
				if sourceAir {
					bonus, err := cellAirDefenseBonus(runtime, *d, *a)
					if err != nil {
						return nil, nil, err
					}
					defense += bonus
				}
				pairs[[2]string{a.ID, d.ID}] = cellCombatPair{offense: offense, defense: defense}
			}
		}
	}
	battle, err := newCellCombatBattle(attackers, defenders, pairs)
	return battle, scales, err
}

// The field's dynamic strike uses GetOffense, not the separate GetAttack
// helper. Do not import its wooden-ship multiplier into ordinary cell rounds.
// Existing legacy materialized modifiers remain until the complete pinned
// source pair-stat/SLIC profile is selected; this is not that broader admission.
func cellCombatAttackModifier(state State, runtime *rules.RuntimeRules, unit, target Unit) int {
	modifier := combatModifierWithRuntime(state, runtime, unit, true)
	for _, city := range state.Cities {
		if city.TileID == unit.TileID {
			modifier += effectsModifierAgainst(cityLocalEffects(state, city), true, target.Domain)
		}
	}
	return modifier
}

type cellCombatIdentity struct {
	side                  int
	id, army, owner, tile string
}

// Owned scalar values survive BOTH in-place edits and root-replacing callbacks.
func cellCombatBinding(target *preparedArmyCombatTarget) []cellCombatIdentity {
	bound := make([]cellCombatIdentity, 0, len(target.attackerUnits)+len(target.defenderUnits))
	for side, units := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
		for _, unit := range units {
			bound = append(bound, cellCombatIdentity{side, unit.ID, unit.ArmyID, unit.OwnerID, unit.TileID})
		}
	}
	return bound
}

func applyCellCombat(state *State, command Command, p combatPayload, sources Sources, runtime *rules.RuntimeRules) (*CombatResult, json.RawMessage, error) {
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		ctx := sources.context
		if ctx == nil {
			return nil, nil, ErrNativeSourceFrameUnavailable
		}
		if a := sources.nativeParticipantProgress; a != nil && a.strategicOpportunity != nil {
			return runNativeSourceFieldCombat(state, command, p, sources, runtime)
		}
		return runNativeSourceCellCombat(ctx, state, command, p, sources, runtime)
	}
	execution, err := beginCellCombatExecution(state, command, p, sources, runtime)
	if err != nil {
		return nil, nil, err
	}
	battle, scales, ctx := execution.battle, execution.scales, execution.ctx
	attackerID, owner := execution.attackerID, execution.defenderID
	if err := execution.resolve(state, sources); err != nil {
		return nil, nil, err
	}
	result := &CombatResult{Version: CellCombatVersion, NoncombatPolicyVersion: rules.CellNoncombatPolicyVersion, AdmissionVersion: p.AdmissionVersion, TargetTileID: p.TargetTileID, AttackerArmyID: attackerID}
	if err := writeCellCombatHealth(state, battle, scales); err != nil {
		return nil, nil, err
	}
	// KillUnits queues each casualty AFTER_CURRENT at the same list head;
	// GameEventManager/PointerList::InsertAt therefore dispatch in reverse.
	for n := len(battle.dead) - 1; n >= 0; n-- {
		id := battle.dead[n]
		unit, ok := unitByID(*state, id)
		if !ok {
			continue
		}
		isAttacker := unit.OwnerID == command.ActorPlayerID
		cause, killer := NativeUnitDeathAttacked, command.ActorPlayerID
		if isAttacker {
			cause, killer = NativeUnitDeathDiedInAttack, owner
		}
		if hasEffect(unit.Effects, EffectDeathEffectsHappy) {
			recordUnitLossForPeaceMovement(state, *unit)
		}
		if err := removeUnitAndCargoContext(ctx, state, id, cause, killer, runtime); err != nil {
			return nil, nil, err
		}
	}
	for _, member := range battle.attackers.members {
		unit, exists := unitByID(*state, member.id)
		if exists && hasEffect(unit.Effects, EffectSingleUse) {
			if err := battle.trace.append(cellCombatTraceEvent{kind: "aftermath-death", id: member.id, reason: "single-use"}); err != nil {
				return nil, nil, err
			}
			if err := removeUnitAndCargoContext(ctx, state, unit.ID, NativeUnitDeathSingleUse, "", runtime); err != nil {
				return nil, nil, err
			}
		}
	}
	for _, member := range battle.attackers.members {
		if _, alive := unitByID(*state, member.id); !alive {
			continue
		}
		crashed, err := deductCellCombatCost(ctx, state, member.id, runtime)
		if err != nil {
			return nil, nil, err
		}
		if crashed {
			if err := battle.trace.append(cellCombatTraceEvent{kind: "aftermath-death", id: member.id, reason: "out-of-fuel"}); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := execution.applyAftermath(state, command, p, result, sources, runtime); err != nil {
		return nil, nil, err
	}
	if err := execution.enterVictory(state, command, p, result, runtime); err != nil {
		return nil, nil, err
	}
	return execution.finish(*state, command.ActorPlayerID, result)
}

// Aggregate actual battle-interval losses include cargo and fuel/single-use
// deaths, without exporting a roster or miscounting pre-battle war trader losses.
func cellCombatSideCounts(state State, attacker, defender string) (int, int) {
	a, d := 0, 0
	for _, unit := range state.Units {
		if unit.OwnerID == attacker {
			a++
		} else if unit.OwnerID == defender {
			d++
		}
	}
	return a, d
}

func cellCombatVictoryEnterable(state State, army Army, tileID string, runtime *rules.RuntimeRules) bool {
	// Existing bare v1 saves have no configured terrain-domain rules. Keep that
	// explicitly legacy boundary; do not fabricate native cell-surface history.
	if runtime == nil || !runtime.Movement.Configured {
		return runtime == nil || runtime.NativeCellObjectsVersion == ""
	}
	tile, known := tileByID(state, tileID)
	if !known {
		return false
	}
	members := combatArmyUnits(state, army)
	var domains []string
	for _, unit := range members {
		domains = append(domains, movementDomains(state, *unit)...)
	}
	return canEnterMovementTile(state, runtime, army.OwnerID, members, domains, tile)
}

// Charge the actual attack while still at its authorized origin. A last-fuel
// crash removes the force BEFORE victory movement/capture can be awarded.
func deductCellCombatCost(ctx context.Context, state *State, id string, runtime *rules.RuntimeRules) (bool, error) {
	unit, ok := unitByID(*state, id)
	if !ok {
		return false, errCellCombatUnavailable
	}
	cost := 1
	if runtime != nil && runtime.Constants.SpecialActionMoveCost > 0 {
		cost = runtime.Constants.SpecialActionMoveCost
	}
	refuel := false
	if hasEffect(unit.Effects, EffectNoFuelThenCrash) && unit.Fuel <= 1 {
		// Do not reintroduce AI-039 through the old unselected source helper's
		// ANY-city fallback. Legacy admission uses ordinary owned refuel sites.
		if unit.NativeMovement == nil {
			refuel = unitCanRefuel(*state, *unit)
		} else {
			var err error
			refuel, err = nativeUnitCanRefuel(*state, *unit, runtime)
			if err != nil {
				return false, err
			}
		}
	}
	after, crashed, err := nativeUnitMoveBudget(*unit, cost, 1, refuel)
	if err != nil {
		return false, err
	}
	*unit = after
	if crashed {
		if err := removeUnitAndCargoContext(ctx, state, id, NativeUnitDeathOutOfFuel, "", runtime); err != nil {
			return false, err
		}
	}
	return crashed, nil
}
