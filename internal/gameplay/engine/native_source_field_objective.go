package engine

import (
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeFieldAttackGoal = "GOAL_ATTACK"

// Only implement the installed HotEnemy/AttackUnit/CanAttack profile. In
// particular a modded goal with additional class gates cannot use this task.
func nativeFieldAttackDefinition(row rules.OriginalAIIndexedRecord) bool {
	return row.Record.ID == nativeFieldAttackGoal && slices.Equal(row.Record.Values("SquadClass"), []string{"CanAttack"}) && slices.Equal(row.Record.Values("TargetOwner"), []string{"HotEnemy"}) && slices.Contains(row.Record.Values("TargetType"), "AttackUnit") && slices.Equal(row.Record.Values("Execute"), []string{"ORDER_ATTACK"})
}

// Observer substitute for AddGoalsForArmy's omniscient broadcast. Keep one
// field subject: a detected invader on our territory precedes other detected
// forces, then stable army identity breaks ties. Never read foreign army rosters.
func observedNativeFieldTarget(s State, actor string) *NativeSourceGoal {
	s.NativeMapIntelligence = nil
	sight := MovementSight(s, actor, false)
	cities := map[string]bool{}
	for _, c := range s.Cities {
		if observedPhysicalCity(s, actor, sight, c) {
			cities[c.TileID] = true
		}
	}
	var best *NativeSourceGoal
	home := false
	for _, u := range s.Units {
		if !sight[u.TileID] || !MovementUnitVisible(s, actor, sight, u) || u.OwnerID == actor || !playersAtWar(s, actor, u.OwnerID) || !physicalBodyToken(u.ArmyID) || cities[u.TileID] {
			continue
		}
		tile, ok := tileByID(s, u.TileID)
		if !ok {
			continue
		}
		invades := tile.OwnerID == actor
		if best == nil || invades && !home || invades == home && u.ArmyID < best.TargetArmyID {
			best = &NativeSourceGoal{TypeID: nativeFieldAttackGoal, TargetArmyID: u.ArmyID, X: tile.X, Y: tile.Y}
			home = invades
		}
	}
	return best
}

func nativeFieldEnabled(s State, actor string, elements []rules.OriginalAIGoalElement) (bool, error) {
	cities := 0
	for _, c := range s.Cities {
		if c.OwnerID == actor {
			cities++
		}
	}
	for _, g := range elements {
		if g.GoalID == nativeFieldAttackGoal {
			eval, exec, err := g.Limits(cities)
			return eval > 0 && exec > 0, err
		}
	}
	return false, nil
}

func (s *nativeSourceResolutionSession) refreshNativeFieldObjective(ref NativeSourceCallbackReference, elements []rules.OriginalAIGoalElement, row rules.OriginalAIIndexedRecord) error {
	p, ok := playerByIDValue(*s.state, s.actor)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(s.state.NativeSourceTurn.Scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex]
	slot.FieldObjective = nil
	if p.Controller != ControllerAI || !nativeFieldAttackDefinition(row) {
		return nil
	}
	enabled, err := nativeFieldEnabled(*s.state, p.ID, elements)
	if err != nil || !enabled {
		return err
	}
	target := observedNativeFieldTarget(*s.state, s.actor)
	if target != nil {
		registry := s.state.NativeSourceTurn.Scheduler
		if registry.NextGoalSequence == math.MaxUint64 {
			return ErrNativeSourceFrameUnavailable
		}
		target.TypeIndex = row.Ordinal
		target.Created = ref
		target.Sequence = registry.NextGoalSequence
		registry.NextGoalSequence++
		slot.FieldObjective = target
	}
	return nil
}

// NextStrategicState can change the effective policy after MiscTargets. A
// historical subject is not permission to act under a newly disabled budget.
func nativeFieldApproachAtCallback(s State, ref NativeSourceCallbackReference, own []Unit, slot NativeSourceSchedulerSlot, r *rules.RuntimeRules) (*NativeStrategicOpportunity, error) {
	g := slot.FieldObjective
	if g == nil || g.Created.Actor != ref.Actor || g.Created.FrameTurn != ref.FrameTurn || g.Created.PlayerRound != ref.PlayerRound || g.Created.ParticipantInvocation != ref.ParticipantInvocation || g.Created.FrameGeneration >= ref.FrameGeneration {
		return nil, nil
	}
	cursor, err := nativeParticipantCursorFor(s, ref.Actor, r)
	if err != nil || cursor == nil {
		return nil, err
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, err
	}
	strategy, err := program.Strategy(cursor.CurrentStrategy.Base, cursor.CurrentStrategy.Overlays)
	if err != nil {
		return nil, err
	}
	elements, err := strategy.Goals()
	if err != nil {
		return nil, err
	}
	enabled, err := nativeFieldEnabled(s, ref.Actor, elements)
	if !enabled || err != nil {
		return nil, err
	}
	return observedNativeFieldApproach(s, ref.Actor, own, slot.Work, g, r), nil
}

// Choose one ordinary action for a disclosed subject. Prefer contact to an
// approach by a more distant squad; ties follow source roster order.
func observedNativeFieldApproach(s State, actor string, own []Unit, work *NativeSourceSchedulerWork, g *NativeSourceGoal, r *rules.RuntimeRules) *NativeStrategicOpportunity {
	if g == nil || work == nil || r == nil {
		return nil
	}
	current := observedNativeFieldTarget(s, actor)
	if current == nil || current.TargetArmyID != g.TargetArmyID || current.X != g.X || current.Y != g.Y {
		return nil
	}
	s.NativeMapIntelligence = nil
	sight := MovementSight(s, actor, false)
	target, ok := tileAtXY(s, g.X, g.Y)
	if !ok {
		return nil
	}
	targetOwner := ""
	var defenders []rules.RuntimeUnitDefinition
	blocked := map[string]bool{}
	for _, u := range s.Units {
		if sight[u.TileID] && MovementUnitVisible(s, actor, sight, u) {
			blocked[u.TileID] = true
			if u.TileID == target.ID {
				d, known := r.Unit(u.TypeID)
				if !known || !nativeFieldCombatTypeEligible(d) {
					return nil
				}
				defenders = append(defenders, d)
			}
			if u.ArmyID == current.TargetArmyID {
				targetOwner = u.OwnerID
			}
		}
	}
	for _, c := range s.Cities {
		if observedPhysicalCity(s, actor, sight, c) {
			blocked[c.TileID] = true
		}
	}
	var approach *NativeStrategicOpportunity
	attackers := map[string]bool{}
	for _, sq := range work.Squads {
		if nativeSourceSettlementAgentCanBid(sq, retail.ClassAttack) && sq.Agents[0].ID == sq.ID {
			attackers[sq.ID] = true
		}
	}
	for _, u := range own {
		if u.OwnerID != actor || !attackers[u.ArmyID] || u.Attack <= 0 || u.Domain != DomainLand || u.TransportID != "" || u.InSpace || u.Asleep || u.Fortified || unitCurrentHealth(u) <= 0 || u.Movement <= 0 {
			continue
		}
		from, ok := tileByID(s, u.TileID)
		if !ok {
			continue
		}
		if c, ok := cityByTile(s, from.ID); ok && c.OwnerID == actor {
			continue
		}
		d, known := r.Unit(u.TypeID)
		if !known || !nativeFieldCombatTypeEligible(d) {
			continue
		}
		if r.CellCanFightVersion == rules.CellCanFightVersion {
			// The field order is land-only and excludes city combat. No hidden
			// unit, live HP, cargo manifest or foreign roster informs this quote.
			can, known, err := rules.SourceArmyCanFight([]rules.RuntimeUnitDefinition{d}, defenders, false, false)
			if err != nil || !known || !can {
				continue
			}
		}
		if s.adjacent(from, target) {
			if target.Ruin != nil || !domainCanEnter(r, []string{u.Domain}, effectiveTerrainAtTile(s, target)) || s.Phase.Mode == turns.ModeHybrid && !slices.Contains(nativeReplayComponent(s, actor), targetOwner) {
				continue
			}
			return &NativeStrategicOpportunity{Kind: CommandCombat, UnitID: u.ID, Target: u.ArmyID, TileID: target.ID}
		}
		if approach != nil {
			continue
		}
		var step string
		originDistance := s.TileDistance(from, target)
		best := originDistance
		for _, tile := range s.Tiles {
			if !sight[tile.ID] || blocked[tile.ID] || tile.Ruin != nil || !s.adjacent(from, tile) || tile.OwnerID != "" && tile.OwnerID != actor {
				continue
			}
			d := s.TileDistance(tile, target)
			if d >= originDistance || d > best || d == best && step != "" && step <= tile.ID {
				continue
			}
			if !domainCanEnter(r, []string{u.Domain}, effectiveTerrainAtTile(s, tile)) {
				continue
			}
			ready, err := nativeExploreStepAllowed(s, r, u, tile)
			if err != nil || !ready {
				continue
			}
			best, step = d, tile.ID
		}
		if step != "" {
			approach = &NativeStrategicOpportunity{Kind: CommandMoveUnit, UnitID: u.ID, TileID: step}
		}
	}
	return approach
}
