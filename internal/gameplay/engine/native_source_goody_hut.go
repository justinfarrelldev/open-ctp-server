package engine

import (
	"context"
	"slices"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceHutDecision is the observer MatchResources input, not the source
// raw priority or canonical position-strength cache. The target had a current
// hut and no disclosed occupants at BeginScheduler. The foreign-center term
// and any unobserved choke are omitted, not reported as known source values.
// Actual move
// admission and the ordinary ruin body still run independently.
type NativeSourceHutDecision struct {
	MapCallback   NativeSourceCallbackReference    `json:"map_callback"`
	Strategy      rules.OriginalAIRetainedStrategy `json:"strategy"`
	HomeX         int                              `json:"home_x"`
	HomeY         int                              `json:"home_y"`
	ChokePoint    *bool                            `json:"choke_point,omitempty"`
	Priority      int64                            `json:"priority"`
	NeededWitness retail.Strength                  `json:"needed_witness"`
}

func (p *NativeSourceHutDecision) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceHutDecision
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceHutDecision(next)
	return nil
}

func cloneNativeSourceHutDecision(p *NativeSourceHutDecision) *NativeSourceHutDecision {
	if p == nil {
		return nil
	}
	next := *p
	next.Strategy.Overlays = slices.Clone(p.Strategy.Overlays)
	next.ChokePoint = copyMapValue(p.ChokePoint)
	return &next
}

func nativeSourceHutTarget(state State, actor string, goal NativeSourceGoal) (Tile, error) {
	tile, known := nativeSourceSettlementPosition(state, goal)
	if !known || !MovementSight(state, actor, false)[tile.ID] {
		// AddMiscMapTargets accepts sticky positive memory. It cannot prove
		// that Get_Invalid still sees a hut, nor that a remembered hut is gone.
		return Tile{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	return tile, nil
}

func nativeSourceHutSite(state State, actor string, tile Tile, r *rules.RuntimeRules) (bool, error) {
	if (tile.OwnerID != "" && tile.OwnerID != actor) || tile.Ruin == nil {
		return false, nil
	}
	environment, err := sourceCellEnvironmentPrepared(state, tile, r)
	if err != nil || !nativeSourceHutLand(environment.Movement) {
		return false, err
	}
	visible := MovementSight(state, actor, true)
	if !slices.ContainsFunc(state.Fog, func(row FogObservation) bool { return row.PlayerID == actor && row.TileID == tile.ID }) {
		return false, nil // cannot omit the UnexploredBonus without its sticky predicate
	}
	for _, city := range state.Cities {
		if city.TileID == tile.ID {
			return false, nil
		}
	}
	for _, unit := range state.Units {
		if unit.TileID == tile.ID && MovementUnitVisible(state, actor, visible, unit) {
			return false, nil
		}
	}
	return true, nil
}

func nativeSourceHutLand(mask rules.NativeMovementMask) bool {
	return mask&(rules.NativeMoveLand|rules.NativeMoveMountain) != 0 && mask&(rules.NativeMoveSea|rules.NativeMoveShallowWater|rules.NativeMoveSpace) == 0
}

func nativeSourceHutDecisionValues(ctx context.Context, state State, goal NativeSourceGoal, p NativeSourceHutDecision, d goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord) (int64, retail.Strength, error) {
	var zero retail.Strength
	if d.ID != goal.TypeID || d.Targets != retail.GoalTargetGoodyHut || !nativeSourceZeroStepMoveOrder(d.Order) || d.RequiredClass != retail.ClassExplore || d.RallyFirst || d.Incremental || d.TargetProtectionWonderID != "" || d.ThreatenBonus != 0 || state.Topology == nil {
		return 0, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	grid := state.Topology
	if p.HomeX < 0 || p.HomeY < 0 || goal.X < 0 || goal.Y < 0 || p.HomeX >= grid.Width || goal.X >= grid.Width || p.HomeY >= grid.Height || goal.Y >= grid.Height {
		return 0, zero, ErrNativeSourceFrameUnavailable
	}
	elements, err := strategy.Goals()
	if err != nil {
		return 0, zero, err
	}
	for _, element := range elements {
		if element.GoalID != d.ID {
			continue
		}
		weights := d.PriorityWeights(retail.Utility(element.Priority))
		if weights.Threat != 0 || weights.EnemyValue != 0 || weights.AlliedValue != 0 || weights.Power != 0 {
			return 0, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		weights.DistanceEnemy = 0 // no complete authorized foreign-center reader
		dx, dy := state.TileDelta(Tile{X: p.HomeX, Y: p.HomeY}, Tile{X: goal.X, Y: goal.Y})
		// The released Compute_Raw_Priority does not read the catalog's
		// InVisionRange/NoBarbarian/CanAttack bonuses. The known land and
		// explored predicates do not deduct the sea or unexplored penalties.
		priority, err := retail.RawPriority(weights, retail.PriorityFacts{CanUseSea: true, HomeSquaredDistance: float64(dx)*float64(dx) + float64(dy)*float64(dy), ChokePoint: p.ChokePoint != nil && *p.ChokePoint})
		if err != nil || priority == retail.BadUtility {
			return 0, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		force, err := d.StrengthPolicy(strategy)
		if err != nil {
			return 0, zero, err
		}
		if force.Force != (retail.ForceMatch{}) || force.NeverSatisfied {
			return 0, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		needed, err := retail.ComputeNeededGoalStrength(ctx, force, retail.GoalStrengthFacts{Position: retail.GoalStrengthObservation{Known: true, Estimated: true}})
		return int64(priority), needed.Strength, err
	}
	return 0, zero, ErrNativeSourceTurnCallbacksUnavailable
}

func (s *nativeSourceResolutionSession) evaluateNativeSourceHutGoal(boundsRead *goalBoundsRead, ref NativeSourceCallbackReference, goal NativeSourceGoal, d goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord) (*NativeSourceGoalEvaluation, bool, error) {
	if !s.processing || goal.Created.Callback != NativeSourceCallbackMiscTargets || goal.TargetCityID != "" {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	state := *s.state
	tile, err := nativeSourceHutTarget(state, s.actor, goal)
	if err != nil || tile.Ruin == nil {
		return nil, err == nil, err // CTPGoal::Get_Invalid
	}
	eligible, err := nativeSourceHutSite(state, s.actor, tile, s.runtime)
	if err != nil {
		return nil, false, err
	}
	if !eligible {
		return nil, false, ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, s.actor, s.runtime)
	if err != nil || cursor == nil || cursor.MapAnalysis == nil {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	bounds, known, err := boundsRead.own(s)
	if err != nil || !known {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	area, err := retail.RestoreEmpireBounds(bounds)
	if err != nil {
		return nil, false, err
	}
	x, y, known := area.Center()
	if !known {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	p := NativeSourceHutDecision{MapCallback: cursor.MapAnalysis.Callback, Strategy: cursor.CurrentStrategy, HomeX: x, HomeY: y}
	// The local kernel can prove absence in a uniform 3x3. Never read a
	// non-current neighbor or the canonical hidden grassfire mask.
	frame, err := nativeSourceSettlementObservation(s.ctx, state, s.actor, s.runtime)
	if err != nil {
		return nil, false, err
	}
	cells := []retail.ChokeObservedCell{}
	for _, c := range frame.Cells {
		if c.LandKnown && !c.Stale {
			cells = append(cells, retail.ChokeObservedCell{X: c.X, Y: c.Y, Land: c.Land, Current: true})
		}
	}
	if choke, known, err := retail.ObserveChokePoint(s.ctx, frame.Grid, cells, goal.X, goal.Y); err != nil {
		return nil, false, err
	} else if known {
		p.ChokePoint = &choke
	}
	p.Priority, p.NeededWitness, err = nativeSourceHutDecisionValues(s.ctx, state, goal, p, d, strategy)
	if err != nil {
		return nil, false, err
	}
	return &NativeSourceGoalEvaluation{Callback: ref, Hut: cloneNativeSourceHutDecision(&p)}, false, nil
}

func validateNativeSourceHutDecision(goal NativeSourceGoal, preparation *nativeExploreStaticPreparation, refs *nativeSchedulerReferenceValidator) error {
	e := goal.Evaluation
	if e == nil || e.Hut == nil || goal.TargetCityID != "" || goal.Created.Callback != NativeSourceCallbackMiscTargets || goal.Created.Actor != refs.actor || e.Callback.PlayerRound < goal.Created.PlayerRound || e.Callback.EventSerial <= goal.Created.EventSerial || e.RawPriority != nil || e.Needed != nil || e.PriorityBounds != nil || e.Explore != nil || e.Settlement != nil || e.City != nil || e.CityDecision != nil || e.SettlementDecision != nil || e.Unavailable != "" {
		return ErrNativeSourceFrameUnavailable
	}
	if err := refs.validate(e.Callback); err != nil {
		return err
	}
	p := e.Hut
	m, ref := p.MapCallback, e.Callback
	ordinal, known := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackMapAnalysis)
	if !known || m.Callback != NativeSourceCallbackMapAnalysis || m.EventKind != NativeSourceEventBeginTurn || m.CallbackOrdinal != ordinal || m.SubjectID != "" || m.MatchCycle != 0 || m.Actor != ref.Actor || m.EventActor != ref.Actor || m.Version != ref.Version || m.RulesHash != ref.RulesHash || m.ProgramHash != ref.ProgramHash || m.NativeIdentityHash != ref.NativeIdentityHash || m.FrameStage != NativeSourceStageCallback || m.ParticipantInvocation != ref.ParticipantInvocation || m.PlayerRound != ref.PlayerRound || m.FrameTurn != ref.FrameTurn || m.EventSerial == 0 || m.EventSerial >= ref.EventSerial || m.FrameGeneration == 0 || m.FrameGeneration >= ref.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := refs.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	policies, err := preparation.policies(refs.state.Rules.ContentHash, refs.runtime, program)
	if err != nil {
		return err
	}
	d, known := policies.Goal(goal.TypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	strategy, err := preparation.strategy(program, p.Strategy)
	if err != nil {
		return err
	}
	priority, needed, err := nativeSourceHutDecisionValues(context.Background(), refs.state, goal, *p, d, strategy)
	if err != nil {
		return err
	}
	if priority != p.Priority || needed != p.NeededWitness {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// Offer only an affordable first step of a completely observed land route.
func nativeSourceHutStep(ctx context.Context, state State, actor string, goal NativeSourceGoal, armyID string, r *rules.RuntimeRules) (Tile, bool, error) {
	if err := ctx.Err(); err != nil {
		return Tile{}, false, err
	}
	target, err := nativeSourceHutTarget(state, actor, goal)
	if err != nil {
		return Tile{}, false, err
	}
	valid, err := nativeSourceHutSite(state, actor, target, r)
	if err != nil {
		return Tile{}, false, err
	}
	if !valid {
		return Tile{}, false, nil
	}
	army, known := armyByID(&state, armyID)
	if !known || army.OwnerID != actor || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return Tile{}, false, ErrNativeSourceTurnCallbacksUnavailable
	}
	unit, known := unitByID(state, army.UnitIDs[0])
	if !known || unit.OwnerID != actor || unit.InSpace || unit.TransportID != "" || unit.FirstMove == nil || !validNativeUnitMovement(unit.NativeMovement) {
		return Tile{}, false, ErrNativeSourceTurnCallbacksUnavailable
	}
	d, known := r.Unit(unit.TypeID)
	if !known || d.Mobility == nil || d.OriginalClass == nil {
		return Tile{}, false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if d.OriginalClass.Nuclear || d.MaxFuel != 0 || d.TransportCapacity != 0 || unit.MaxFuel != 0 || unit.CargoCapacity != 0 || unit.NativeMovement.Current <= 0 || d.Mobility.Movement&(rules.NativeMoveLand|rules.NativeMoveMountain) == 0 || d.Mobility.Movement&rules.NativeMoveAir != 0 {
		return Tile{}, false, nil // Pretest_Bid's hut land-unit requirement
	}
	from, known := tileByID(state, unit.TileID)
	if !known {
		return Tile{}, false, ErrNativeSourceFrameUnavailable
	}
	if from.OwnerID != "" && from.OwnerID != actor {
		return Tile{}, false, nil
	}
	return nativeSourceObservedArmyApproach(ctx, state, *army, *unit, target, r)
}

func nativeSourceHutBid(ctx context.Context, state State, actor string, goal NativeSourceGoal, squad retail.AllocationSquad, d goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord, r *rules.RuntimeRules) (retail.AllocationBid, retail.AllocationStrength, error) {
	bid := retail.AllocationBid{GoalID: nativeSourceGoalAllocationID(goal), AgentID: squad.ID, Value: retail.BadUtility}
	var fresh retail.AllocationStrength
	if len(squad.Agents) != 1 {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	a := squad.Agents[0]
	if a.Dead || !a.Executable || a.Class&d.RequiredClass != d.RequiredClass {
		return bid, fresh, nil
	}
	if a.ID != squad.ID || goal.Evaluation == nil || goal.Evaluation.Hut == nil {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	_, ready, err := nativeSourceHutStep(ctx, state, actor, goal, squad.ID, r)
	if err != nil || !ready {
		return bid, fresh, err
	}
	army, _ := armyByID(&state, squad.ID)
	unit, _ := unitByID(state, army.UnitIDs[0])
	unitType, _ := r.Unit(unit.TypeID)
	nation := nationForID(&state, nationForPlayer(state, actor))
	if nation == nil || unit.NativeMovement.Current <= 0 {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	obsolete := slices.ContainsFunc(unitType.ObsoleteBy, func(advance string) bool { return slices.Contains(nation.Advances, advance) })
	from, _ := tileByID(state, unit.TileID)
	dx, dy := state.TileDelta(from, Tile{X: goal.X, Y: goal.Y})
	raw, present := strategy.Scalar("DistanceModifierFactor")
	if !present {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	modifier, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return bid, fresh, err
	}
	// Get_Target_Owner reads the hut tile, not the mover's current cell.
	target, known := nativeSourceSettlementPosition(state, goal)
	if !known {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	owner, allowed := -1, false
	if target.OwnerID != "" {
		self, found := playerByIDValue(state, actor)
		row := nativeDiplomaticParticipantFor(&state, actor)
		if target.OwnerID != actor || !found || self.NativeIndex == nil || row == nil || row.Incursion == nil {
			return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
		}
		owner = *self.NativeIndex
		allowed = row.Incursion.Mask&(uint32(1)<<uint(owner)) != 0
	}
	weights := retail.BidWeights{DistanceModifier: retail.Utility(modifier), Obsolete: d.ObsoleteArmyBonus, Trespassing: d.TrespassingArmyBonus}
	facts := retail.BidFacts{
		PretestPassed: true, TargetOwner: owner, IncursionAllowed: allowed,
		Special: a.Class&retail.ClassSpecial != 0, Attack: unitType.Attack, ZOC: unitType.ZOC,
		Obsolete: obsolete, MinimumMovement: unit.NativeMovement.Current,
		SquaredDistance: float64(dx)*float64(dx) + float64(dy)*float64(dy),
	}
	bid.Value, err = retail.MatchingValue(retail.Utility(goal.Evaluation.Hut.Priority), weights, facts)
	if err != nil {
		return bid, fresh, err
	}
	strength, err := nativeSourceArmyRawStrength(ctx, state, actor, army.ID, r)
	if err != nil {
		return bid, fresh, err
	}
	strength.Agents = 1
	return bid, retail.AllocationStrength{AgentID: a.ID, Strength: strength}, nil
}
