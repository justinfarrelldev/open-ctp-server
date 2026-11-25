package engine

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Request-private execution state, never a serialized callback/body authority.
// All fields are built by the accepted ordinary body after target admission.
// Extracting this shared body is preparation for real source-event dispatch,
// not evidence that that dispatcher has been joined.
type cellCombatExecution struct {
	ctx                              context.Context
	battle                           *cellCombatBattle
	scales                           map[string]float64
	presentation                     *cellPresentationBinding
	attackerID, defenderID           string
	beforeAttackers, beforeDefenders int
	overrun                          bool
}

// This MUTATES the owned command trial (admission/war/fought/visibility). Quotes
// must keep using prepareCellCombatTarget/bindCellCombatBattle, never this body.
func beginCellCombatExecution(state *State, command Command, p combatPayload, sources Sources, runtime *rules.RuntimeRules) (*cellCombatExecution, error) {
	if _, err := prepareCellCombatTarget(state, command, p, runtime); err != nil {
		return nil, err
	}
	if p.AdmissionVersion != "" {
		if err := admitLegacyCellCombat(state, p.AdmissionVersion); err != nil {
			return nil, err
		}
	}
	target, err := prepareCellCombatTarget(state, command, p, runtime)
	if err != nil {
		return nil, err
	}
	if _, _, err = bindCellCombatBattle(*state, target, runtime); err != nil {
		return nil, errCellCombatUnavailable
	}
	ctx := sources.context
	if ctx == nil {
		ctx = context.Background()
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	attackerID, owner := target.attackers.ID, target.defenderOwner
	if _, err = cellAssaultBuildings(*state, p.TargetTileID, runtime); err != nil {
		return nil, err
	}
	bound := cellCombatBinding(target)
	recordDiplomaticHotAttack(state, command.ActorPlayerID, owner)
	if err = setWarStateContext(ctx, state, command.ActorPlayerID, owner, true); err != nil {
		return nil, err
	}
	rebound, err := prepareCellCombatTarget(state, command, p, runtime)
	if err != nil || !slices.Equal(bound, cellCombatBinding(rebound)) {
		return nil, errCellCombatUnavailable
	}
	// War may replace roots. Never retain the pre-war participant/stat pointers.
	battle, scales, err := bindCellCombatBattle(*state, rebound, runtime)
	if err != nil {
		return nil, errCellCombatUnavailable
	}
	if err = forceNativeCellCombatVision(state, rebound, runtime); err != nil {
		return nil, err
	}
	for _, side := range [][]*Unit{rebound.attackerUnits, rebound.defenderUnits} {
		for _, unit := range side {
			markUnitFought(unit, runtime)
		}
	}
	if _, err = cellAssaultBuildings(*state, p.TargetTileID, runtime); err != nil {
		return nil, err
	}
	presentation, err := bindBattlePresentation(*state, command, rebound, runtime)
	if err != nil {
		return nil, err
	}
	beforeAttackers, beforeDefenders := cellCombatSideCounts(*state, command.ActorPlayerID, owner)
	return &cellCombatExecution{ctx: ctx, battle: battle, scales: scales, presentation: presentation, attackerID: attackerID, defenderID: owner, beforeAttackers: beforeAttackers, beforeDefenders: beforeDefenders, overrun: cellCombatDefendersCanBeOverrun(rebound.defenderUnits, runtime)}, nil
}

// A source RunCombat step can use resolveRound with the same bound field and
// RNG; the ordinary atomic resolver keeps its complete-loop method below.
func (e *cellCombatExecution) resolveRound(state *State, sources Sources) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	_, err := e.battle.resolveRound(func(bound int) (int, error) {
		if err := e.ctx.Err(); err != nil {
			return 0, err
		}
		if bound != 1000 {
			return 0, errCellCombatUnavailable
		}
		return int(combatRoll(state, sources) % uint64(bound)), nil
	}, false)
	return err
}

func (e *cellCombatExecution) resolve(state *State, sources Sources) error {
	if e.overrun {
		e.battle.trace = &cellCombatTrace{mode: "overrun"}
		// Correct explicit civilian policy, not the original zero-melee bug.
		for n := range e.battle.defenders.members {
			member := &e.battle.defenders.members[n]
			member.hp = 0
			e.battle.dead = append(e.battle.dead, member.id)
			if err := e.battle.recordHit(member); err != nil {
				return err
			}
		}
		return nil
	}
	if err := e.battle.enablePresentation(); err != nil {
		return err
	}
	for !e.battle.done() {
		if err := e.resolveRound(state, sources); err != nil {
			return err
		}
	}
	return e.ctx.Err()
}

// Shared actual aftermath, separated from victory movement so the source driver
// can queue its real VictoryMoveOrder instead of moving inside the parent event.
func (e *cellCombatExecution) applyAftermath(state *State, command Command, p combatPayload, result *CombatResult, sources Sources, runtime *rules.RuntimeRules) error {
	remainingAttackers, remainingDefenders := cellCombatSideCounts(*state, command.ActorPlayerID, e.defenderID)
	result.AttackerCasualties = max(0, e.beforeAttackers-remainingAttackers)
	result.DefenderCasualties = max(0, e.beforeDefenders-remainingDefenders)
	if err := applyCellAssaultAftermath(e.ctx, state, command.ActorPlayerID, p.TargetTileID, runtime, sources); err != nil {
		return err
	}
	// Always re-read current rosters after death/root-replacing callbacks.
	_, alive := armyByID(state, e.attackerID)
	if !alive {
		result.Outcome = CombatOutcomeDefenderHeld
		if !cellCombatAnyLivingMember(*state, e.battle.attackers, command.ActorPlayerID) {
			defenders := make([]*Unit, 0)
			for n := range state.Units {
				unit := &state.Units[n]
				if unit.OwnerID == e.defenderID && unit.TileID == p.TargetTileID && unit.TransportID == "" && !unit.InSpace && unitCurrentHealth(*unit) > 0 {
					defenders = append(defenders, unit)
				}
			}
			reward, err := applyLegacyVictoryEnslavement(state, defenders, runtime)
			if err != nil {
				return err
			}
			result.EnslavedPopulation = reward
		}
	} else if combatCellHasDefenders(*state, command.ActorPlayerID, p.TargetTileID) || !cellCombatHasVictorySurvivor(*state, e.battle.attackers, e.scales) {
		result.Outcome = CombatOutcomeRetreated
	} else {
		result.Outcome = CombatOutcomeAttackerWon
		reward, err := applyLegacyArmyVictoryEnslavement(state, e.attackerID, runtime)
		if err != nil {
			return err
		}
		result.EnslavedPopulation = reward
	}
	return applyCellVeteranAftermath(e.ctx, state, e.battle.attackers, e.battle.defenders, e.scales, result.Outcome == CombatOutcomeAttackerWon, runtime, sources)
}
func (e *cellCombatExecution) enterVictory(state *State, command Command, p combatPayload, result *CombatResult, runtime *rules.RuntimeRules) error {
	if result.Outcome != CombatOutcomeAttackerWon {
		return nil
	}
	army, alive := armyByID(state, e.attackerID)
	if alive && armyCanCaptureTargetCity(*state, *army, p.TargetTileID) && cellCombatVictoryEnterable(*state, *army, p.TargetTileID, runtime) {
		moveArmyToTile(state, e.attackerID, p.TargetTileID)
		captured, err := captureCityAtContext(e.ctx, state, command.ActorPlayerID, p.TargetTileID, runtime)
		if err != nil {
			return err
		}
		result.CapturedCityID = captured
	}
	return nil
}
func (e *cellCombatExecution) finish(state State, actor string, result *CombatResult) (*CombatResult, json.RawMessage, error) {
	if err := e.ctx.Err(); err != nil {
		return nil, nil, err
	}
	var err error
	result.Presentation, err = e.presentation.finish(e.battle, result.Outcome)
	if err != nil {
		return nil, nil, err
	}
	if result.Outcome == CombatOutcomeAttackerWon {
		result.Presentation.WinnerSide = "attacker"
	} else if !cellCombatAnyLivingMember(state, e.battle.attackers, actor) && cellCombatAnyLivingMember(state, e.battle.defenders, e.defenderID) {
		result.Presentation.WinnerSide = "defender"
	}
	raw, err := json.Marshal(result)
	return result, raw, err
}
