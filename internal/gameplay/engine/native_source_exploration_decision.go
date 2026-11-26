package engine

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

const nativeExploreDecisionVersion = "ctp2-observer-exploration-decision-v1"

// A planning decision, NOT the unknown source RawPriority/position strength.
// AI-001 excludes looking behind fog to rank exploration or size an unseen
// target army. Information-gathering uses observed home distance and the source
// unexplored/strategy bonuses, omitting undisclosed foreign-center/choke terms.
// NeededWitness is the optimistic exploration proposal's matching input, not a
// claim that the target is empty. Normal path/command admission must still run.
// The real source facts remain nil/UNKNOWN in NativeSourceGoalEvaluation.
type NativeSourceExploreDecision struct {
	Version       string                           `json:"version"`
	MapCallback   NativeSourceCallbackReference    `json:"map_callback"`
	Strategy      rules.OriginalAIRetainedStrategy `json:"strategy"`
	HomeX         int                              `json:"home_x"`
	HomeY         int                              `json:"home_y"`
	Priority      int64                            `json:"priority"`
	NeededWitness retail.Strength                  `json:"needed_witness"`
	Estimated     bool                             `json:"estimated"`
}

func (p *NativeSourceExploreDecision) UnmarshalJSON(raw []byte) error {
	var next NativeSourceExploreDecision
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &next.Version, "map_callback": &next.MapCallback, "strategy": &next.Strategy, "home_x": &next.HomeX, "home_y": &next.HomeY, "priority": &next.Priority, "needed_witness": &next.NeededWitness, "estimated": &next.Estimated}); err != nil {
		return err
	}
	if next.Version == nativeExploreDecisionVersion {
		next.Version = nativeExploreDecisionVersion
	}
	*p = next
	return nil
}
func cloneNativeSourceExploreDecision(p *NativeSourceExploreDecision) *NativeSourceExploreDecision {
	if p == nil {
		return nil
	}
	next := *p
	next.Strategy.Overlays = append([]string{}, p.Strategy.Overlays...)
	return &next
}

func nativeExploreDecisionValues(ctx context.Context, state State, goal NativeSourceGoal, p NativeSourceExploreDecision, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (int64, retail.Strength, error) {
	reader := exploreGoalReader{definition: definition}
	return reader.decisionValues(ctx, state.Topology, goal, p, program, nil)
}

// A reader owns a single goal definition. Effective strategy records are
// immutable; no live map, reference or goal evaluation is memoized here.
type exploreGoalReader struct {
	definition goalpolicy.OriginalGoalPolicy
	strategy   *rules.OriginalAIEffectiveRecord
	force      retail.GoalStrengthPolicy
	terms      exploreStaticTerms
}

// Valid only inside the historical scan's current immutable goal reader.
// No coordinates, priority result, callback or persisted witness is reused.
type exploreStaticTerms struct {
	strategy *rules.OriginalAIEffectiveRecord
	goalID   string
	weights  retail.PriorityWeights
	needed   retail.Strength
}

func (g *exploreGoalReader) strengthPolicy(s *rules.OriginalAIEffectiveRecord) (retail.GoalStrengthPolicy, error) {
	if s != nil && g.strategy == s {
		return g.force, nil
	}
	force, err := g.definition.StrengthPolicy(s)
	if err == nil {
		g.strategy, g.force = s, force
	}
	return force, err
}

func (g *exploreGoalReader) decisionValues(ctx context.Context, grid *topology.Grid, goal NativeSourceGoal, p NativeSourceExploreDecision, program *rules.OriginalAIProgram, preparation *nativeExploreStaticPreparation) (int64, retail.Strength, error) {
	if err := validateExploreGeometry(grid, goal.X, goal.Y, &p, g.definition.Targets == retail.GoalTargetUnexplored && g.definition.Order.ID == "ORDER_MOVE"); err != nil {
		return 0, retail.Strength{}, err
	}
	strategy, err := preparation.strategy(program, p.Strategy)
	if err != nil {
		return 0, retail.Strength{}, err
	}
	cacheable := preparation != nil && preparation.scanProgram == program && &preparation.reader == g && ctx == context.Background()
	hit := cacheable && g.terms.strategy == strategy && g.terms.goalID == goal.TypeID
	w := g.terms.weights
	if !hit {
		w, err = g.exploreWeights(preparation, strategy, goal.TypeID)
		if err != nil {
			return 0, retail.Strength{}, err
		}
	}
	value, err := explorePriority(grid, goal.X, goal.Y, &p, w)
	if err != nil {
		return 0, retail.Strength{}, err
	}
	if hit {
		return value, g.terms.needed, nil
	}
	force, err := g.strengthPolicy(strategy)
	if err != nil {
		return 0, retail.Strength{}, err
	}
	// Only the source Special force block is joined here; don't use a frontier
	// information probe as a substitute for an offensive force requirement.
	if force.Force != (retail.ForceMatch{}) {
		return 0, retail.Strength{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	witness, err := retail.ComputeNeededGoalStrength(ctx, force, retail.GoalStrengthFacts{Position: retail.GoalStrengthObservation{Known: true, Estimated: true}})
	if err != nil || !witness.Known {
		return 0, retail.Strength{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	if cacheable {
		g.terms = exploreStaticTerms{strategy: strategy, goalID: goal.TypeID, weights: w, needed: witness.Strength}
	}
	return value, witness.Strength, nil
}

func validateExploreGeometry(grid *topology.Grid, x, y int, p *NativeSourceExploreDecision, moveToUnexplored bool) error {
	if p.Version != nativeExploreDecisionVersion || !p.Estimated || !moveToUnexplored || grid == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := grid.Validate(); err != nil {
		return err
	}
	if p.HomeX < 0 || p.HomeY < 0 || p.HomeX >= grid.Width || p.HomeY >= grid.Height || x < 0 || y < 0 || x >= grid.Width || y >= grid.Height {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func explorePriority(grid *topology.Grid, x, y int, p *NativeSourceExploreDecision, w retail.PriorityWeights) (int64, error) {
	dx, dy := math.Abs(float64(x-p.HomeX)), math.Abs(float64(y-p.HomeY))
	if grid.WrapX() {
		dx = math.Min(dx, float64(grid.Width)-dx)
	}
	if grid.WrapY() {
		dy = math.Min(dy, float64(grid.Height)-dy)
	}
	value := float64(w.Priority) + float64(w.Unexplored) + math.Sqrt(dx*dx+dy*dy)*float64(w.DistanceHome)
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= float64(retail.BadUtility) || value >= float64(retail.MaxUtility) {
		return 0, fmt.Errorf("observer exploration decision outside utility range")
	}
	return int64(math.Trunc(value)), nil
}

func (g *exploreGoalReader) exploreWeights(preparation *nativeExploreStaticPreparation, strategy *rules.OriginalAIEffectiveRecord, id string) (retail.PriorityWeights, error) {
	var zero retail.PriorityWeights
	elements, err := preparation.strategyGoals(strategy)
	if err != nil {
		return zero, err
	}
	found := false
	var priority retail.Utility
	for _, element := range elements {
		if element.GoalID == id {
			if found {
				return zero, ErrNativeSourceFrameUnavailable
			}
			found = true
			priority = retail.Utility(element.Priority)
		}
	}
	if !found {
		return zero, ErrNativeSourceFrameUnavailable
	}
	w := g.definition.PriorityWeights(priority)
	if w.Threat != 0 || w.EnemyValue != 0 || w.AlliedValue != 0 || w.Power != 0 {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	return w, nil
}

func (s *nativeSourceResolutionSession) beginAIExploreRun() (exploreWriterRead, error) {
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil {
		return noExploreDecision, nil
	}
	return s.beginExploreWriterRead(player)
}

func noExploreDecision(NativeSourceGoal, goalpolicy.OriginalGoalPolicy) (*NativeSourceExploreDecision, error) {
	return nil, nil
}

// HUMAN allocation still commits real resources. Its observer estimate is
// produced only within the actual owned BeginScheduler PRIMARY, never by an
// AI command projector or from serialized decision data.
type exploreWriterRead func(NativeSourceGoal, goalpolicy.OriginalGoalPolicy) (*NativeSourceExploreDecision, error)

func (s *nativeSourceResolutionSession) beginHumanExploreRun(ref NativeSourceCallbackReference) (exploreWriterRead, error) {
	if !s.processing {
		return nil, ErrNativeSourceFrameUnavailable
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.Controller != ControllerHuman || player.NativeIndex == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor); err != nil {
		return nil, err
	}
	return s.beginExploreWriterRead(player)
}

// Confined to adjacent non-writing rows of an owned scheduler trial. No
// decision, map observation or physical action is inherited by the next row.
func (s *nativeSourceResolutionSession) beginExploreWriterRead(player Player) (exploreWriterRead, error) {
	cities, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return nil, err
	}
	if len(cities) != 0 {
		admitted, err := nativeSourcePopulatedExploreScope(*s.state, s.actor, s.runtime, cities)
		if err != nil {
			return nil, err
		}
		if !admitted {
			return noExploreDecision, nil
		}
	}
	work := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	return func(goal NativeSourceGoal, definition goalpolicy.OriginalGoalPolicy) (*NativeSourceExploreDecision, error) {
		return s.exploreDecisionForRoster(work, goal, definition)
	}, nil
}

func (s *nativeSourceResolutionSession) exploreDecisionForRoster(work *NativeSourceSchedulerWork, goal NativeSourceGoal, definition goalpolicy.OriginalGoalPolicy) (*NativeSourceExploreDecision, error) {
	eligible := false
	if work != nil {
		for _, squad := range work.Squads {
			for _, agent := range squad.Agents {
				if !agent.Dead && agent.Class&definition.RequiredClass != 0 {
					army, known := armyByID(s.state, agent.ID)
					if !known || len(army.UnitIDs) != 1 {
						continue
					}
					unit, known := unitByID(*s.state, army.UnitIDs[0])
					if !known || unit.OwnerID != s.actor || unit.TransportID != "" || unit.InSpace {
						continue
					}
					d, known := s.runtime.Unit(unit.TypeID)
					// Only ordinary Settlers join this information-gathering
					// policy, before first settlement or in the populated writer
					// scope above. General scouts and military workloads remain
					// outside this conservative observer policy.
					eligible = eligible || known && d.NativeSettlement != nil && d.NativeSettlement.Land && d.MaxFuel == 0 && d.TransportCapacity == 0
				}
			}
		}
	}
	if !eligible {
		return nil, nil
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil || cursor == nil || cursor.MapAnalysis == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	bounds, known, err := readAdmittedEmpireBounds(*s.state, s.actor, s.runtime)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, nil
	}
	area, err := retail.RestoreEmpireBounds(bounds)
	if err != nil {
		return nil, err
	}
	x, y, known := area.Center()
	if !known {
		return nil, nil
	}
	p := &NativeSourceExploreDecision{Version: nativeExploreDecisionVersion, MapCallback: cursor.MapAnalysis.Callback, Strategy: cursor.CurrentStrategy, HomeX: x, HomeY: y, Estimated: true}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return nil, err
	}
	p.Priority, p.NeededWitness, err = nativeExploreDecisionValues(s.ctx, *s.state, goal, *p, definition, program)
	if err != nil {
		return nil, err
	}
	return cloneNativeSourceExploreDecision(p), nil
}

// Live writer admission only, not historical validation. Source exploration
// has no no-city rule; this deliberately conservative observer-policy scope
// joins one home city with its ordinary Settlers, including survivors that have
// moved away. Source AddExploreTargets/Compute_Raw_Priority impose no home-tile
// colocation. It does not infer an empty target, reconstruct empire bounds, or
// invalidate retained data after movement.
func nativeSourcePopulatedExploreScope(state State, actor string, r *rules.RuntimeRules, cities []string) (bool, error) {
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil || *player.NativeIndex <= 0 {
		return false, nil
	}
	if len(cities) != 1 {
		return false, nil
	}
	city, known := cityByID(state, cities[0])
	if !known || city.OwnerID != actor {
		return false, ErrNativeSourceFrameUnavailable
	}
	units, armies, err := sourceExploreRosters(state, actor)
	if err != nil {
		return false, err
	}
	if len(units) == 0 || len(armies) != len(units) || state.Topology == nil {
		return false, nil
	}
	if err := state.Topology.Validate(); err != nil {
		return false, err
	}
	armyIDs := make(map[string]bool, len(armies))
	for _, id := range armies {
		armyIDs[id] = true
	}
	for _, id := range units {
		unit, known := unitByID(state, id)
		if !known || unit.OwnerID != actor || unit.Domain != DomainLand || unit.MaxFuel != 0 || unit.CargoCapacity != 0 || unit.TransportID != "" || unit.InSpace || !armyIDs[unit.ArmyID] {
			return false, nil
		}
		origin, known := tileByID(state, unit.TileID)
		if !known || origin.X < 0 || origin.Y < 0 || origin.X >= state.Topology.Width || origin.Y >= state.Topology.Height {
			return false, nil
		}
		army, known := armyByID(&state, unit.ArmyID)
		if !known || army.OwnerID != actor || len(army.UnitIDs) != 1 || army.UnitIDs[0] != unit.ID || !nativeArmyOrdersKnownEmpty(*army) {
			return false, nil
		}
		d, known := r.Unit(unit.TypeID)
		if !known || d.Domain != DomainLand || d.NativeSettlement == nil || !d.NativeSettlement.Land || d.MaxFuel != 0 || d.TransportCapacity != 0 || d.OriginalClass == nil || d.OriginalClass.Nuclear {
			return false, nil
		}
	}
	return true, nil
}

// Both roster getters validate physical membership. This actor-only pair
// needs no cell query index and no second runtime compilation or physical
// walk. Nothing is admitted across calls (including context checkpoints).
func sourceExploreRosters(state State, actor string) ([]string, []string, error) {
	if state.NativePhysicalOrderError != nil {
		return nil, nil, state.NativePhysicalOrderError
	}
	if state.NativePhysicalOrder == nil {
		return nil, nil, ErrNativePhysicalOrderUnknown
	}
	rt, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, nil, err
	}
	if err := validateNativePhysicalOrder(state, rt); err != nil {
		return nil, nil, err
	}
	physical := SourcePhysicalRosterReader{order: state.NativePhysicalOrder}
	units, err := physical.Actor(actor)
	if err != nil {
		return nil, nil, err
	}
	if enabled, err := nativeArmyRosterEnabledWithRuntime(&state, rt); err != nil || !enabled {
		return nil, nil, ErrNativeArmyRosterUnknown
	}
	if err := validateNativeArmyRoster(state, rt); err != nil {
		return nil, nil, err
	}
	reader := SourceActorArmyRosterReader{roster: state.NativeArmyRoster}
	armies, err := reader.Actor(actor)
	return units, armies, err
}

func validateNativeSourceExploreDecision(state State, actor string, goal NativeSourceGoal, r *rules.RuntimeRules) error {
	return validateNativeSourceExploreDecisionWithRefs(goal, nil, newNativeSchedulerReferenceValidator(state, actor, r))
}

func validateNativeSourceExploreDecisionWithRefs(goal NativeSourceGoal, preparation *nativeExploreStaticPreparation, refs *nativeSchedulerReferenceValidator) error {
	e := goal.Evaluation
	if e == nil || e.Explore == nil {
		return nil
	}
	if e.RawPriority != nil || e.Needed != nil || e.PriorityBounds != nil || e.Settlement != nil || e.City != nil || e.Unavailable != "unobserved-target" {
		return fmt.Errorf("exploration decision masquerades as source knowledge")
	}
	if err := refs.validate(e.Callback); err != nil {
		return err
	}
	return validateHistoricalExploreDecision(goal, refs.actor, refs.state.Topology, refs.state.Rules.ContentHash, refs.runtime, preparation)
}

// After the live callback check, only pinned rule data, the bound grid and
// the archived goal can affect the result. Keep this seam world-free: the
// exact historical Sort run reuses this part, never the live clock check.
func validateHistoricalExploreDecision(goal NativeSourceGoal, actor string, grid *topology.Grid, rulesHash string, r *rules.RuntimeRules, preparation *nativeExploreStaticPreparation) error {
	e := goal.Evaluation
	p := e.Explore
	before, after := &p.MapCallback, &e.Callback
	ordinal, known := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackMapAnalysis)
	if !known || before.Version != after.Version || before.CallbackOrdinal != ordinal || before.FrameStage != NativeSourceStageCallback || before.SubjectID != "" || before.MatchCycle != 0 || before.EventSerial == 0 || before.EventSerial >= after.EventSerial {
		return ErrNativeSourceFrameUnavailable
	}
	if before.Actor != actor || before.EventActor != actor || before.Callback != NativeSourceCallbackMapAnalysis || before.EventKind != NativeSourceEventBeginTurn || before.RulesHash != after.RulesHash || before.ProgramHash != after.ProgramHash || before.NativeIdentityHash != after.NativeIdentityHash || before.PlayerRound != after.PlayerRound || before.ParticipantInvocation != after.ParticipantInvocation || before.FrameTurn != after.FrameTurn || before.FrameGeneration >= after.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	shared := preparation != nil && preparation.producers != nil && preparation.scanProgram != nil && preparation.runtime == r && preparation.rulesHash == rulesHash
	if shared {
		if k := preparation.lookupProducer(goal.TypeID, p.Strategy); k != nil {
			if err := validateExploreGeometry(grid, goal.X, goal.Y, p, true); err != nil {
				return err
			}
			priority, err := explorePriority(grid, goal.X, goal.Y, p, k.weights)
			if err != nil {
				return err
			}
			if priority != p.Priority || k.needed != p.NeededWitness {
				return ErrNativeSourceFrameUnavailable
			}
			return nil
		}
	}
	program, err := preparation.exploreProgram(r)
	if err != nil {
		return err
	}
	policies, err := preparation.policies(rulesHash, r, program)
	if err != nil {
		return err
	}
	reader, known := preparation.goalReader(policies, goal.TypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	priority, witness, err := reader.decisionValues(context.Background(), grid, goal, *p, program, preparation)
	if err != nil {
		return err
	}
	if priority != p.Priority || witness != p.NeededWitness {
		return ErrNativeSourceFrameUnavailable
	}
	if shared {
		preparation.rememberProducer(goal.TypeID, reader.terms)
	}
	return nil
}

// Preserve the established immediate founding pass when an ordinary local
// founding task is already actionable. Information gathering is unnecessary
// then. A real earlier moving pass is different: its retained plans must go
// through actual Sort/rollback, never disappear through this preference.
func nativeSourcePreferReadySettlement(state State, actor string, goals []NativeSourceGoal, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) bool {
	if w != nil && w.Matching != nil && w.Matching.Move != nil {
		return false
	}
	for _, goal := range goals {
		if goal.Evaluation == nil || goal.Evaluation.Settlement == nil || goal.Evaluation.Needed == nil {
			continue
		}
		priority, known := nativeSourcePriorityFloor(goal)
		if !known || priority <= int64(retail.BadUtility) {
			continue
		}
		for _, unit := range state.Units {
			if unit.OwnerID != actor || unit.ArmyID == "" || !validNativeUnitMovement(unit.NativeMovement) || unit.NativeMovement.Current <= 0 {
				continue
			}
			tile, known := tileByID(state, unit.TileID)
			if !known || tile.X != goal.X || tile.Y != goal.Y {
				continue
			}
			army, known := armyByID(&state, unit.ArmyID)
			if known && len(army.UnitIDs) == 1 && foundingUnitEligiblePrepared(&state, unit, r, army) {
				return true
			}
		}
	}
	return false
}

func nativeSourceDecisionNeeded(goal NativeSourceGoal) *retail.Strength {
	if goal.Evaluation == nil {
		return nil
	}
	if goal.Evaluation.Explore != nil {
		return &goal.Evaluation.Explore.NeededWitness
	}
	if goal.Evaluation.Hut != nil {
		return &goal.Evaluation.Hut.NeededWitness
	}
	return goal.Evaluation.Needed
}

// This preparation lives only inside one read-only scheduler validation with
// fixed runtime inputs. Only the scheduler scan supplies an already checked program.
// Retain only successful immutable compilations; no actor/world result is kept.
type nativeExploreStaticPreparation struct {
	producers       *exploreSweepProducers
	producer        *exploreProducerInputs
	lastPolicies    *goalpolicy.OriginalGoalPolicies
	lastGoal        string
	reader          exploreGoalReader
	scanProgram     *rules.OriginalAIProgram
	goals           []rules.OriginalAIGoalElement
	runtime         *rules.RuntimeRules
	rulesHash       string
	program         *rules.OriginalAIProgram
	goalPolicies    *goalpolicy.OriginalGoalPolicies
	strategyProgram *rules.OriginalAIProgram
	strategyKey     rules.OriginalAIRetainedStrategy
	effective       *rules.OriginalAIEffectiveRecord
}

func (p *nativeExploreStaticPreparation) goalReader(policies *goalpolicy.OriginalGoalPolicies, id string) (*exploreGoalReader, bool) {
	if p != nil && p.lastPolicies == policies && p.lastGoal == id && policies != nil {
		return &p.reader, true
	}
	goal, ok := policies.Goal(id)
	if !ok {
		return nil, false
	}
	reader := exploreGoalReader{definition: goal}
	if p == nil {
		return &reader, true
	}
	p.lastPolicies, p.lastGoal, p.reader = policies, id, reader
	return &p.reader, true
}

func (p *nativeExploreStaticPreparation) exploreProgram(r *rules.RuntimeRules) (*rules.OriginalAIProgram, error) {
	if p != nil && p.runtime == r && p.scanProgram != nil {
		return p.scanProgram, nil
	}
	return r.NativeController.Program()
}

func (p *nativeExploreStaticPreparation) strategyGoals(strategy *rules.OriginalAIEffectiveRecord) ([]rules.OriginalAIGoalElement, error) {
	if p == nil || p.scanProgram == nil || strategy != p.effective {
		return strategy.Goals()
	}
	if p.goals != nil {
		return p.goals, nil
	}
	goals, err := strategy.Goals()
	if err == nil {
		p.goals = goals
	}
	return goals, err
}

func (p *nativeExploreStaticPreparation) policies(rulesHash string, r *rules.RuntimeRules, program *rules.OriginalAIProgram) (*goalpolicy.OriginalGoalPolicies, error) {
	return p.policiesForReplay(context.Background(), rulesHash, r, program)
}

func (p *nativeExploreStaticPreparation) policiesForReplay(ctx context.Context, rulesHash string, r *rules.RuntimeRules, program *rules.OriginalAIProgram) (*goalpolicy.OriginalGoalPolicies, error) {
	if ctx != context.Background() {
		p = nil
	}
	if p != nil && p.runtime == r && p.rulesHash == rulesHash && p.program == program && p.goalPolicies != nil {
		return p.goalPolicies, nil
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(ctx, program, goalpolicy.OrderPin{ContentHash: rulesHash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if err == nil && p != nil && p.runtime == r && p.rulesHash == rulesHash {
		p.program = program
		p.goalPolicies = policies
	}
	return policies, err
}

func (p *nativeExploreStaticPreparation) strategy(program *rules.OriginalAIProgram, key rules.OriginalAIRetainedStrategy) (*rules.OriginalAIEffectiveRecord, error) {
	if p != nil && p.effective != nil && p.strategyProgram == program && equalRetainedSortStrategy(p.strategyKey, key) {
		return p.effective, nil
	}
	_, effective, err := program.AdvanceRetainedStrategy(key, nil)
	if err == nil && p != nil {
		p.bindComposedStrategy(program, key, effective)
	}
	return effective, err
}

func (p *nativeExploreStaticPreparation) bindComposedStrategy(program *rules.OriginalAIProgram, key rules.OriginalAIRetainedStrategy, effective *rules.OriginalAIEffectiveRecord) {
	p.strategyKey = key
	p.strategyKey.Overlays = slices.Clone(key.Overlays)
	p.strategyProgram = program
	p.effective = effective
	p.goals = nil
}
