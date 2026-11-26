package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is the source scheduler's own live data, not an imported observer
// scheduler_runtime checkpoint. Genuine startup/live births and processed/new
// squad mixtures retain separate constructor/class receipts. Class processing
// is joined, but constructor strength0 is NOT positive-force matching or plan
// execution authority; those consumers require their actual source writers.
type NativeSourceSchedulerWork struct {
	Coastal           *NativeSourceCoastalMission    `json:"coastal,omitempty"`
	HumanSortHistory  []*NativeSourceHumanSort       `json:"human_sort_history,omitempty"`
	HumanSort         *NativeSourceHumanSort         `json:"human_sort,omitempty"`
	GoalRemovals      []NativeSourceGoalRemoval      `json:"goal_removals,omitempty"`
	Sort              *NativeSourceMatchSort         `json:"sort,omitempty"`
	MatchingHistory   []*NativeSourceMatchingPass    `json:"matching_history,omitempty"`
	Matching          *NativeSourceMatchingPass      `json:"matching,omitempty"`
	AgentDeaths       []NativeSourceAgentDeath       `json:"agent_deaths,omitempty"`
	Classes           *NativeSourceSquadClassPass    `json:"classes,omitempty"`
	SquadBirths       []NativeSourceSquadBirth       `json:"squad_births,omitempty"`
	Squads            []retail.AllocationSquad       `json:"squads"`
	NewSquads         []retail.AllocationSquad       `json:"new_squads"`
	Matches           []retail.AllocationPlan        `json:"matches"`
	TotalAgents       int32                          `json:"total_agents"`
	CommittedAgents   int32                          `json:"committed_agents"`
	ExecCounts        nativeSourceGoalCounts         `json:"exec_counts"`
	PrunedCounts      nativeSourceGoalCounts         `json:"pruned_counts"`
	MaxUndercommitted *int64                         `json:"max_undercommitted,omitempty"`
	LastGoalChanges   *NativeSourceCallbackReference `json:"last_goal_changes,omitempty"`
}
type nativeSourceGoalCounts map[string]int32

func (p *nativeSourceGoalCounts) UnmarshalJSON(raw []byte) error {
	value, err := decodeNativeScalarMap[int32](raw)
	if err == nil {
		*p = value
	}
	return err
}

type NativeSourceGoalEvaluation struct {
	CityDecision       *NativeSourceCityDecision         `json:"city_decision,omitempty"`
	SettlementDecision *NativeSourceSettlementDecision   `json:"settlement_decision,omitempty"`
	Hut                *NativeSourceHutDecision          `json:"hut,omitempty"`
	Explore            *NativeSourceExploreDecision      `json:"explore,omitempty"`
	City               *NativeSourceCityEvaluation       `json:"city,omitempty"`
	PriorityBounds     *NativeSourcePriorityBounds       `json:"priority_bounds,omitempty"`
	Settlement         *NativeSourceSettlementEvaluation `json:"settlement,omitempty"`
	Callback           NativeSourceCallbackReference     `json:"callback"`
	RawPriority        *int64                            `json:"raw_priority,omitempty"`
	Needed             *retail.Strength                  `json:"needed,omitempty"`
	Unavailable        string                            `json:"unavailable"`
}

func (p *NativeSourceSchedulerWork) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("source scheduler work exceeds bound")
	}
	type plain NativeSourceSchedulerWork
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceSchedulerWork(next)
	return nil
}
func (p *NativeSourceGoalEvaluation) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<10 {
		return fmt.Errorf("source goal evaluation exceeds bound")
	}
	type plain NativeSourceGoalEvaluation
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceGoalEvaluation(next)
	return nil
}
func newNativeSourceSchedulerWork(ids ...string) *NativeSourceSchedulerWork {
	w := &NativeSourceSchedulerWork{Squads: []retail.AllocationSquad{}, NewSquads: []retail.AllocationSquad{}, Matches: []retail.AllocationPlan{}, ExecCounts: map[string]int32{}, PrunedCounts: map[string]int32{}}
	for _, id := range ids {
		w.ExecCounts[id] = 0
		w.PrunedCounts[id] = 0
	}
	return w
}
func cloneNativeSourceSchedulerWork(p *NativeSourceSchedulerWork) *NativeSourceSchedulerWork {
	if p == nil {
		return nil
	}
	next := *p
	next.Coastal = cloneNativeSourceCoastalMission(p.Coastal)
	next.GoalRemovals = slices.Clone(p.GoalRemovals)
	next.Matching = cloneNativeSourceMatchingPass(p.Matching)
	next.Sort = cloneNativeSourceMatchSort(p.Sort)
	next.HumanSort = cloneNativeSourceHumanSort(p.HumanSort)
	if p.HumanSortHistory != nil {
		next.HumanSortHistory = make([]*NativeSourceHumanSort, len(p.HumanSortHistory))
		for i, sorted := range p.HumanSortHistory {
			next.HumanSortHistory[i] = cloneNativeSourceHumanSort(sorted)
		}
	}
	if p.MatchingHistory != nil {
		next.MatchingHistory = make([]*NativeSourceMatchingPass, len(p.MatchingHistory))
		for i, pass := range p.MatchingHistory {
			next.MatchingHistory[i] = cloneNativeSourceMatchingPass(pass)
		}
	}
	next.AgentDeaths = slices.Clone(p.AgentDeaths)
	for i := range next.AgentDeaths {
		next.AgentDeaths[i].OwnerRound = copyMapValue(next.AgentDeaths[i].OwnerRound)
		next.AgentDeaths[i].OwnerInvocation = copyMapValue(next.AgentDeaths[i].OwnerInvocation)
		next.AgentDeaths[i].Birth.Callback = copyMapValue(p.AgentDeaths[i].Birth.Callback)
		next.AgentDeaths[i].Birth.RuinMove = copyMapValue(p.AgentDeaths[i].Birth.RuinMove)
		next.AgentDeaths[i].Removed = copyMapValue(p.AgentDeaths[i].Removed)
	}
	next.Classes = cloneNativeSourceSquadClassPass(p.Classes)
	next.SquadBirths = slices.Clone(p.SquadBirths)
	for i := range next.SquadBirths {
		next.SquadBirths[i].Callback = copyMapValue(p.SquadBirths[i].Callback)
		next.SquadBirths[i].RuinMove = copyMapValue(p.SquadBirths[i].RuinMove)
	}
	next.Squads = slices.Clone(p.Squads)
	next.NewSquads = slices.Clone(p.NewSquads)
	next.Matches = slices.Clone(p.Matches)
	for i := range next.Squads {
		next.Squads[i].Agents = slices.Clone(p.Squads[i].Agents)
	}
	for i := range next.NewSquads {
		next.NewSquads[i].Agents = slices.Clone(p.NewSquads[i].Agents)
	}
	for i := range next.Matches {
		next.Matches[i].Bids = slices.Clone(p.Matches[i].Bids)
	}
	next.ExecCounts = maps.Clone(p.ExecCounts)
	next.PrunedCounts = maps.Clone(p.PrunedCounts)
	next.MaxUndercommitted = copyMapValue(p.MaxUndercommitted)
	next.LastGoalChanges = copyMapValue(p.LastGoalChanges)
	return &next
}
func cloneNativeSourceGoalEvaluation(p *NativeSourceGoalEvaluation) *NativeSourceGoalEvaluation {
	if p == nil {
		return nil
	}
	next := *p
	next.CityDecision = copyMapValue(p.CityDecision)
	next.SettlementDecision = copyMapValue(p.SettlementDecision)
	next.Explore = cloneNativeSourceExploreDecision(p.Explore)
	next.Hut = cloneNativeSourceHutDecision(p.Hut)
	next.PriorityBounds = copyMapValue(p.PriorityBounds)
	next.Settlement = cloneNativeSourceSettlementEvaluation(p.Settlement)
	next.City = cloneNativeSourceCityEvaluation(p.City)
	next.RawPriority = copyMapValue(p.RawPriority)
	next.Needed = copyMapValue(p.Needed)
	return &next
}

func validateNativeSchedulerDataReference(state State, ref NativeSourceCallbackReference, actor string, runtime *rules.RuntimeRules) error {
	return newNativeSchedulerReferenceValidator(state, actor, runtime).validate(ref)
}

// One read-only pass over a single actor's historical scheduler receipts.
// The state and rules are fixed for this validator's lexical lifetime.
func newNativeSchedulerReferenceValidator(state State, actor string, runtime *rules.RuntimeRules) *nativeSchedulerReferenceValidator {
	return &nativeSchedulerReferenceValidator{state: state, actor: actor, runtime: runtime}
}

type nativeSchedulerReferenceValidator struct {
	state      State
	actor      string
	runtime    *rules.RuntimeRules
	resolved   bool
	identity   string
	invocation uint64
	round      int32
	birthTurn  int
}

func (v *nativeSchedulerReferenceValidator) validate(ref NativeSourceCallbackReference) error {
	state, actor, runtime := v.state, v.actor, v.runtime
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.CallbackOrdinal != ordinal || ref.EventKind != NativeSourceEventBeginScheduler || ref.Callback != NativeSourceCallbackBeginScheduler || ref.Actor != actor || ref.EventActor != actor || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || runtime.NativeController == nil || ref.ProgramHash != runtime.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound source goal processing namespace")
	}
	if !v.resolved {
		cursor, err := nativeParticipantCursorFor(state, actor, runtime)
		if err != nil {
			return err
		}
		if !v.bindValidatedCursor(cursor) {
			return fmt.Errorf("unbound source goal processing clock")
		}
	}
	if v.identity != ref.NativeIdentityHash || ref.PlayerRound < 1 || ref.PlayerRound > v.round || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > v.invocation || ref.FrameTurn < v.birthTurn || ref.FrameTurn > state.Phase.Turn || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return fmt.Errorf("unbound source goal processing clock")
	}
	return nil
}

// The caller has validated this actor's cursor against the same read-only state
// and runtime. Keep only the scalar bounds needed by historical references.
func (v *nativeSchedulerReferenceValidator) bindValidatedCursor(cursor *NativeParticipantCursor) bool {
	if cursor == nil || cursor.SourceRound == nil {
		return false
	}
	v.identity, v.round, v.invocation, v.birthTurn = cursor.NativeIdentityHash, *cursor.SourceRound, cursor.Invocation, cursor.Genesis.Turn
	v.resolved = true
	return true
}

// Physical changes outside the joined pre-Begin army birth writer make this
// compartment UNKNOWN, not constructor-empty. Existing goal observations remain
// historical data, never execution grants or a source-agent reconstruction.
func invalidateNativeSourceSquadKnowledge(state *State, actor string) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil {
		return
	}
	player, known := playerByIDValue(*state, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) {
		return
	}
	state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work = nil
}

func nativeSourceUnrankedGoal(goal NativeSourceGoal) bool {
	e := goal.Evaluation
	return e != nil && e.Explore == nil && e.Hut == nil && e.RawPriority == nil && e.Needed == nil && (nativeSourceFieldGoal(goal) || e.Unavailable == "unobserved-target" || (e.Unavailable == "unjoined-city-map" && goal.TargetCityID != ""))
}

func validateNativeSourceSchedulerWork(state State, runtime *rules.RuntimeRules) error {
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	definitions := program.RecordIDs("Goal")
	preparation := nativeExploreStaticPreparation{runtime: runtime, rulesHash: state.Rules.ContentHash, scanProgram: program}
	for index, slot := range state.NativeSourceTurn.Scheduler.Slots {
		actor := ""
		for _, player := range state.Players {
			if player.NativeIndex != nil && *player.NativeIndex == index {
				actor = player.ID
				break
			}
		}
		refs := newNativeSchedulerReferenceValidator(state, actor, runtime)
		w := slot.Work
		for _, goals := range [][]NativeSourceGoal{slot.Goals, slot.NewGoals} {
			for _, goal := range goals {
				if e := goal.Evaluation; e != nil {
					if e.CityDecision != nil && e.City == nil {
						return ErrNativeSourceFrameUnavailable
					}
					if err := validateNativeSourceSettlementDecision(state, goal, runtime); err != nil {
						return err
					}
					if e.Hut != nil {
						if err := validateNativeSourceHutDecision(goal, &preparation, refs); err != nil {
							return err
						}
						continue
					}
					if e.Explore != nil {
						if err := validateNativeSourceExploreDecisionWithRefs(goal, &preparation, refs); err != nil {
							return err
						}
						continue
					}
					if e.City != nil {
						if err := validateNativeSourceCityEvaluationWithRefs(goal, refs); err != nil {
							return err
						}
						continue
					}
					if e.Settlement != nil {
						if err := validateNativeSourceSettlementEvaluationWithRefs(goal, refs); err != nil {
							return err
						}
						continue
					}
					definition, known := program.RecordView("Goal", goal.TypeID)
					targets := definition.Values("TargetType")
					_, cityKnown := nativeOwnerCityGoalDefinition(program, goal.TypeID)
					validTarget := nativeSourceFieldGoal(goal) || (e.Unavailable == "unobserved-target" && len(targets) == 1 && targets[0] == "Unexplored") || (e.Unavailable == "unjoined-city-map" && cityKnown && goal.TargetCityID != "")
					if !known || !validTarget || !nativeSourceUnrankedGoal(goal) || e.Callback.PlayerRound < goal.Created.PlayerRound || e.Callback.EventSerial <= goal.Created.EventSerial || actor == "" {
						return fmt.Errorf("unsupported source goal evaluation")
					}
					if err := refs.validate(e.Callback); err != nil {
						return err
					}
				}
			}
		}
		// A real later unit birth invalidates unjoined squad work, not the
		// historical fact that earlier goals had unavailable observations.
		if w == nil {
			continue
		}
		if w.Squads == nil || w.NewSquads == nil || w.Matches == nil || len(w.ExecCounts) != len(definitions) || len(w.PrunedCounts) != len(definitions) {
			return fmt.Errorf("unsupported/unknown source scheduler work")
		}
		if err := validateNativeSourceMatchingWork(state, actor, w, runtime); err != nil {
			return err
		}
		expectedUndercommitted := int64(retail.BadUtility)
		pruned := map[string]int32{}
		var prunedRaw []byte
		if w.HumanSort != nil && w.LastGoalChanges != nil && w.HumanSort.Callback == *w.LastGoalChanges {
			prunedRaw = w.HumanSort.Checkpoint
		}
		if w.Sort != nil && w.LastGoalChanges != nil && w.Sort.Callback == *w.LastGoalChanges {
			prunedRaw = w.Sort.Checkpoint
		}
		if w.Matching != nil && (w.LastGoalChanges == nil || w.LastGoalChanges.FrameGeneration <= w.Matching.Callback.FrameGeneration) {
			prunedRaw = w.Matching.Checkpoint
		}
		if prunedRaw != nil {
			var cp retail.ScheduleCheckpoint
			if err := json.Unmarshal(prunedRaw, &cp); err != nil {
				return err
			}
			if w.Matching != nil && w.Matching.Batch != nil && w.LastGoalChanges != nil && w.LastGoalChanges.FrameGeneration <= w.Matching.Callback.FrameGeneration {
				expectedUndercommitted = int64(cp.Allocation.HighestUndercommitted)
			}
			for _, id := range cp.Allocation.PrunedGoalIDs {
				for _, g := range cp.Input.Goals {
					if g.ID == id {
						pruned[g.TypeID]++
					}
				}
			}
		}
		for _, id := range definitions {
			a, known := w.ExecCounts[id]
			b, other := w.PrunedCounts[id]
			if !known || !other || a != 0 || b != pruned[id] {
				return fmt.Errorf("unsupported source scheduler quota writer")
			}
		}
		if err := validateNativeSourceArmyAgents(state, actor, w, runtime); err != nil {
			return err
		}
		if w.LastGoalChanges != nil {
			if actor == "" || w.MaxUndercommitted == nil || *w.MaxUndercommitted != expectedUndercommitted {
				return fmt.Errorf("source needed-strength reset lost")
			}
			if err := refs.validate(*w.LastGoalChanges); err != nil {
				return err
			}
		} else if w.MaxUndercommitted != nil {
			return fmt.Errorf("source scheduler scalar without actual writer")
		}
		for _, goals := range [][]NativeSourceGoal{slot.Goals, slot.NewGoals} {
			for _, goal := range goals {
				if e := goal.Evaluation; e != nil {
					// The first pass verified every decision; independently bind it to this writer.
					if actor == "" || w.LastGoalChanges == nil || e.Callback != *w.LastGoalChanges || (!nativeSourceUnrankedGoal(goal) && e.Settlement == nil && e.City == nil && e.Explore == nil && e.Hut == nil) || (e.Unavailable == "unjoined-city-map" && !nativeSourceCityEvaluationPrecedesCurrentAgents(e.Callback, w)) {
						return fmt.Errorf("unsupported source goal evaluation")
					}
					if err := refs.validate(e.Callback); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// Exploration with false own sticky sight remains unranked when target facts
// are unavailable. Actual owned city goals can also retain explicit unavailable
// map inputs, but ONLY with genuinely no source agents after dead-agent removal.
// Neither branch fabricates priority0/force0, foreign centers or executed/pruned
// counts. Positive city bids/tasks remain closed until their complete producers
// join; no-agent lifecycle progress is not autonomous matching acceptance.
func (s *nativeSourceResolutionSession) runUnrankedSchedulerPrimary() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.runUnrankedSchedulerPrimaryInTrial(); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) runUnrankedSchedulerPrimaryInTrial() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || !nativeSourcePlayerScriptsExclude(s.runtime, "BeginScheduler") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginScheduler)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	if _, err := SourceActorArmyRoster(*s.state, s.actor); err != nil {
		return err
	}
	if _, err := SourceActorUnitRoster(*s.state, s.actor); err != nil {
		return err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	index := *player.NativeIndex
	original := s.state.NativeSourceTurn.Scheduler.Slots[index]
	if original.Work == nil || s.state.NativeSourceTurn.Scheduler.NeededTransport == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeSourceSchedulerWork(*s.state, s.runtime); err != nil {
		return err
	}
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := trial.processNativeSourceSquads(ref); err != nil {
		return err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	var policies *goalpolicy.OriginalGoalPolicies
	if len(original.Goals)+len(original.NewGoals) > 0 {
		policies, err = goalpolicy.CompileOriginalGoalPolicies(s.ctx, program, goalpolicy.OrderPin{ContentHash: s.state.Rules.ContentHash, OrderSchemaVersion: s.runtime.OrderSchemaVersion, OrderSourceSHA256: s.runtime.OrderSourceSHA256, Orders: s.runtime.Orders})
		if err != nil {
			return err
		}
	}
	slot := &trial.state.NativeSourceTurn.Scheduler.Slots[index]
	// A completed field batch is re-priced next round, after the real reset.
	if w := slot.Work; w.Matching != nil && w.Matching.Batch != nil {
		sch, err := nativeSourceMatchingSchedule(s.ctx, *trial.state, s.actor, w.Matching, s.runtime)
		if err != nil {
			return err
		}
		if !sch.Checkpoint().Done || len(w.MatchingHistory) >= maxNativeSourceGoals {
			return ErrNativeSourceFrameUnavailable
		}
		w.MatchingHistory = append(w.MatchingHistory, cloneNativeSourceMatchingPass(w.Matching))
		w.Matching = nil
		w.Matches = []retail.AllocationPlan{}
		w.CommittedAgents = 0
		w.Sort = nil
	}
	// An exhausted traversal can retain bid plans and cached strength writes,
	// but no outstanding order or commitment. Begin re-evaluates every bid;
	// discard the spent plan list, not the agents' updated strength.
	if w := slot.Work; w.Matching != nil && w.Matching.NoMatch && w.CommittedAgents == 0 {
		if err := retireNativeSourceNoMatch(s.ctx, *trial.state, s.actor, w, s.runtime); err != nil {
			return err
		}
	}
	goals := append(append([]NativeSourceGoal{}, slot.Goals...), slot.NewGoals...)
	kept := []NativeSourceGoal{}
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	elements, err := strategy.Goals()
	if err != nil {
		return err
	}
	// No factory or caller owns this inner clone. Carry the read only from a
	// completed, non-writing exploration iteration to its immediate successor.
	// All other branches (notably invalid-goal removal) drop it by default.
	var previousExplore humanExploreRead
	for _, goal := range goals {
		readExplore := previousExplore
		previousExplore = nil
		if err := s.ctx.Err(); err != nil {
			return err
		}
		definition, known := policies.Goal(goal.TypeID)
		if goal.TargetCityID != "" {
			if _, eligible := nativeOwnerCityGoalDefinition(program, goal.TypeID); !eligible {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			city, exists := cityByID(*trial.state, goal.TargetCityID)
			if !exists || city.OwnerID != s.actor {
				if err := trial.removeNativeSourceInvalidGoal(ref, slot.Work, goal); err != nil {
					return err
				}
				continue
			} // actual Get_Invalid city/owner branch
			if len(slot.Work.Squads) != 0 || len(slot.Work.NewSquads) != 0 || slot.Work.TotalAgents != 0 || slot.Work.CommittedAgents != 0 {
				if !known {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
				evaluation, err := trial.observeNativeSourceCityEvaluation(ref, goal, definition)
				if err != nil {
					return err
				}
				goal.Evaluation = evaluation
				kept = append(kept, goal)
				continue
			}
			// A valid owned target is not an observed complete source map. Keep
			// its unavailable priority/force explicit. With no actual agents no
			// bid/task/order can consume it; positive matching remains unjoined.
			goal.Evaluation = &NativeSourceGoalEvaluation{Callback: ref, Unavailable: "unjoined-city-map"}
			kept = append(kept, goal)
			continue
		}
		if known && nativeSourceSettlementGoalKind(definition.Targets) {
			evaluation, invalid, err := trial.evaluateNativeSourceSettlementGoal(ref, goal, definition)
			if err != nil {
				return err
			}
			if invalid {
				if err := trial.removeNativeSourceInvalidGoal(ref, slot.Work, goal); err != nil {
					return err
				}
				continue
			}
			goal.Evaluation = evaluation
			kept = append(kept, goal)
			continue
		}
		if known && definition.Targets == retail.GoalTargetGoodyHut {
			evaluation, invalid, err := trial.evaluateNativeSourceHutGoal(ref, goal, definition, strategy)
			if err != nil {
				return err
			}
			if invalid {
				if err := trial.removeNativeSourceInvalidGoal(ref, slot.Work, goal); err != nil {
					return err
				}
				continue
			}
			goal.Evaluation = evaluation
			kept = append(kept, goal)
			continue
		}
		if known && goal.TypeID == "GOAL_CHOKEPOINT" && definition.RallyFirst && definition.Targets == retail.GoalTargetChokePoint {
			goal.Evaluation = &NativeSourceGoalEvaluation{Callback: ref, Unavailable: fieldRallyDecision}
			kept = append(kept, goal)
			continue
		}
		if !known || definition.Targets != retail.GoalTargetUnexplored {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		explored := false
		for _, seen := range trial.state.Fog {
			if seen.PlayerID != s.actor {
				continue
			}
			tile, known := tileByID(*trial.state, seen.TileID)
			if !known {
				return ErrNativeSourceFrameUnavailable
			}
			if tile.X == goal.X && tile.Y == goal.Y {
				explored = true
				break
			}
		}
		if explored {
			if err := trial.removeNativeSourceInvalidGoal(ref, slot.Work, goal); err != nil {
				return err
			}
			continue
		} // CTPGoal::Get_Invalid's exact own exploration test.
		// The actual source strength kernel propagates unknown target occupants.
		active := false
		for _, element := range elements {
			if strings.EqualFold(element.GoalID, goal.TypeID) {
				active = true
				break
			}
		}
		if !active {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		force, err := definition.StrengthPolicy(strategy)
		if err != nil {
			return err
		}
		needed, err := retail.ComputeNeededGoalStrength(s.ctx, force, retail.GoalStrengthFacts{})
		if err != nil {
			return err
		}
		if needed.Known {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		var decision *NativeSourceExploreDecision
		if player.Controller == ControllerHuman {
			if readExplore == nil {
				readExplore, err = trial.beginHumanExploreRun(ref)
				if err != nil {
					return err
				}
			}
			decision, err = readExplore(goal, definition)
			previousExplore = readExplore
		} else {
			decision, err = trial.observeNativeSourceExploreDecision(ref, goal, definition)
		}
		if err != nil {
			return err
		}
		goal.Evaluation = &NativeSourceGoalEvaluation{Callback: ref, Unavailable: "unobserved-target", Explore: decision}
		kept = append(kept, goal)
	}
	if player.Controller == ControllerAI && nativeSourcePreferReadySettlement(*trial.state, s.actor, kept, slot.Work, s.runtime) {
		for i := range kept {
			if kept[i].Evaluation != nil {
				kept[i].Evaluation.Explore = nil
			}
		}
	}
	slot.Goals = kept
	slot.NewGoals = []NativeSourceGoal{}
	// Squad processing retained the actual CTPAgent count. Unknown priorities
	// do not fabricate an ordering/quota/bid or compute cached strength.
	// Human Sort publishes removal and the new projection together. Until
	// then retain the last complete human plan/count during this trial.
	if player.Controller != ControllerHuman && (len(slot.Work.Matches) != 0 || slot.Work.CommittedAgents != 0) {
		// Process_Goal_Changes1354–1384 counts surviving goal-agent lists.
		_, retained, err := nativeSourceRetainedCityCommitment(s.ctx, *trial.state, s.actor, slot.Work, s.runtime)
		if err != nil {
			return err
		}
		slot.Work.CommittedAgents = int32(len(nativeSourceLiveGoalCommitments(kept, retained.Allocation.Committed)))
	}
	// Prune_Goals1413–1416 resets evaluation quotas at this actual later goal
	// pass, not on each matching cycle and not by rewriting the older CP.
	for id := range slot.Work.PrunedCounts {
		slot.Work.PrunedCounts[id] = 0
	}
	value := int64(retail.BadUtility)
	slot.Work.MaxUndercommitted = &value
	slot.Work.LastGoalChanges = &ref
	retainedHuman := player.Controller == ControllerHuman && slot.Work.Matching != nil && slot.Work.Matching.Human
	if retainedHuman || len(slot.Work.Matches) != 0 || slot.Work.CommittedAgents != 0 {
		if player.Controller == ControllerHuman {
			if err := trial.sortNativeSourceRetainedHuman(ref, policies, strategy); err != nil {
				return err
			}
		} else if err := trial.sortNativeSourceRetainedCity(ref, policies, strategy); err != nil {
			return err
		}
	}
	trial.state.NativeSourceTurn.Scheduler.NeededTransport[index] = 0
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: 0}); err != nil {
		return err
	}
	if err := trial.bindNativeSourceHumanSortEvent(ref); err != nil {
		return err
	}
	if err := enterNativeSourceCallback(trial.state, NativeSourceCallbackDirectorReleaseScheduler); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	same, err := before.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) releaseDirectorSchedulerPost() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackDirectorReleaseScheduler)
	if err != nil {
		return err
	}
	d := s.state.NativeSourceTurn.Director
	if d == nil || d.Held == nil || d.Held.SchedulerEventSerial != ref.EventSerial {
		return ErrNativeSourceFrameUnavailable
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if row := nativeDiplomaticParticipantFor(trial.state, s.actor); row != nil && row.Negotiations != nil && row.Negotiations.Traversal != nil {
		traversal := row.Negotiations.Traversal
		if !traversal.Complete || traversal.Released != nil {
			return ErrNativeSourceFrameUnavailable
		}
		if s.runtime.NativeActorEventsVersion == rules.NativeActorEventsVersion {
			slot, err := nativeNegotiationReleaseSlot(*trial.state, s.actor)
			if err != nil {
				return err
			}
			work := slot.Work
			if work == nil || work.LastGoalChanges == nil {
				return ErrNativeSourceFrameUnavailable
			}
			traversal.ReleasePrimary = copyMapValue(work.LastGoalChanges)
		}
		traversal.Released = &ref
	}
	trial.state.NativeSourceTurn.Director.Held = nil
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
