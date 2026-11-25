package engine

import (
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the accepted MatchResources opportunity can supply this private battle.
// Re-enter the actual scheduler: it still owns matching, higher-priority tasks,
// other armies' final orders and the Director end request.
func runNativeSourceFieldCombat(state *State, command Command, p combatPayload, sources Sources, r *rules.RuntimeRules) (*CombatResult, json.RawMessage, error) {
	if err := validateStrategicOpportunity(*state, command, r, sources); err != nil {
		return nil, nil, err
	}
	a := sources.nativeParticipantProgress
	if a.matchedSupport || a.strategicOpportunity.Kind != CommandCombat || p.Version != CellCombatVersion || p.AttackerArmyID != a.strategicOpportunity.Target || p.TargetTileID != a.strategicOpportunity.TileID {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	bound := *sources.nativeSourceSession
	bound.state, bound.runtime, bound.sources = state, r, sources
	bound.combat = &nativeCellCombatExecution{command: command, payload: p}
	bound.strategicComplete = true
	next, err := bound.runInline()
	if err != nil {
		return nil, nil, err
	}
	if next != nil || bound.combat.result == nil || bound.combat.raw == nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	return bound.combat.result, bound.combat.raw, nil
}

func (s *nativeSourceResolutionSession) queueNativeFieldCombat(ref NativeSourceCallbackReference, o NativeStrategicOpportunity) error {
	private := s.combat
	a := s.sources.nativeParticipantProgress
	if !s.processing || s.purpose != nativeParticipantExecute || private == nil || a == nil || a.strategicOpportunity == nil || *a.strategicOpportunity != o || a.origin == nil || a.origin.scope.SourceCallback == nil || *a.origin.scope.SourceCallback != ref || o.Kind != CommandCombat || private.command.ID != NativeStrategicOpportunityCommandID(ref) {
		return ErrNativeSourceFrameUnavailable
	}
	h := s.state.NativeSourceTurn
	if h.Events.Combat != nil && h.Events.Combat.Stage != "complete" || h.Director == nil || h.Director.GameActions == nil || h.Director.GameActions.Count != 0 || h.Director.GameActions.EndTurnRequested || s.state.RetailRNG == nil {
		return ErrNativeSourceFrameUnavailable
	}
	target, err := prepareCellCombatTarget(s.state, private.command, private.payload, s.runtime)
	if err != nil {
		return err
	}
	if err = nativeFieldCombatBodyInputs(*s.state, target, s.runtime); err != nil {
		return err
	}
	if !playersAtWar(*s.state, s.actor, target.defenderOwner) || len(target.attackerUnits) != 1 || target.attackerUnits[0].ID != o.UnitID {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// The defender still occupies this cell. Do not ask the empty-cell victory
	// movement predicate until ordinary aftermath has actually removed it.
	tile, ok := tileByID(*s.state, o.TileID)
	if !ok || !movementTerrainEnterable(*s.state, s.runtime, s.actor, target.attackerUnits, []string{DomainLand}, tile, EffectiveTerrain(*s.state, tile.ID)) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	h.Events.Combat = &NativeSourceCellCombat{CommandID: private.command.ID, Actor: s.actor, Defender: target.defenderOwner, ArmyID: target.attackers.ID, TileID: o.TileID, RulesHash: s.state.Rules.ContentHash, Generation: ref.FrameGeneration, Stage: "battle", Steps: []NativeSourceCallbackReference{}, Overrun: cellCombatDefendersCanBeOverrun(target.defenderUnits, s.runtime)}
	return s.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventBattle, Actor: s.actor, SubjectID: target.attackers.ID})
}
