package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"

	"slices"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const maxNativeSourceGoals = 65536

// This is the ONE scheduler goal registry of the explicitly selected native
// source profile. Earlier observer-controller scheduler_runtime checkpoints are
// not imported, re-labelled or used as a second source scheduler authority.
// Human source schedulers exist too; they do not require AI controller work.
type NativeSourceSchedulerState struct {
	NeededTransport  []int32                     `json:"needed_transport,omitempty"`
	Version          string                      `json:"version"`
	NextGoalSequence uint64                      `json:"next_goal_sequence"`
	Slots            []NativeSourceSchedulerSlot `json:"slots"`
}
type NativeSourceSchedulerSlot struct {
	FieldObjective     *NativeSourceGoal                     `json:"field_objective,omitempty"`
	InitialSquadBirths *NativeSourceInitialSquadBirthArchive `json:"initial_squad_births,omitempty"`
	Work               *NativeSourceSchedulerWork            `json:"work,omitempty"`
	Goals              []NativeSourceGoal                    `json:"goals"`
	NewGoals           []NativeSourceGoal                    `json:"new_goals"`
}
type NativeSourceGoal struct {
	TargetArmyID        string                        `json:"target_army_id,omitempty"`
	SettlementValue     *float64                      `json:"settlement_value,omitempty"`
	SettlementEstimated bool                          `json:"settlement_estimated,omitempty"`
	TargetCityID        string                        `json:"target_city_id,omitempty"`
	Evaluation          *NativeSourceGoalEvaluation   `json:"evaluation,omitempty"`
	Sequence            uint64                        `json:"sequence"`
	TypeID              string                        `json:"type_id"`
	TypeIndex           int                           `json:"type_index"`
	X                   int                           `json:"x"`
	Y                   int                           `json:"y"`
	Created             NativeSourceCallbackReference `json:"created"`
}

// A plan argument only, not a persisted callback grant or ordinary-body receipt.
type NativeSourcePositionGoal struct {
	TypeID              string
	X, Y                int
	SettlementValue     *float64
	SettlementEstimated bool
}

func (p *NativeSourceSchedulerState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSchedulerState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceSchedulerState(next)
	return nil
}
func (p *NativeSourceSchedulerSlot) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSchedulerSlot
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceSchedulerSlot(next)
	return nil
}
func (p *NativeSourceGoal) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceGoal
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	// Thousands of retained rows may name the same retail record. Reuse
	// its immutable spelling, not its policy or any validation result.
	if next.TypeID == "GOAL_EXPLORE" {
		next.TypeID = "GOAL_EXPLORE"
	}
	*p = NativeSourceGoal(next)
	return nil
}
func cloneNativeSourceSchedulerSlot(p NativeSourceSchedulerSlot) NativeSourceSchedulerSlot {
	p.FieldObjective = copyMapValue(p.FieldObjective)
	p.Goals = slices.Clone(p.Goals)
	p.NewGoals = slices.Clone(p.NewGoals)
	for i := range p.Goals {
		p.Goals[i].Evaluation = cloneNativeSourceGoalEvaluation(p.Goals[i].Evaluation)
		p.Goals[i].SettlementValue = copyMapValue(p.Goals[i].SettlementValue)
	}
	for i := range p.NewGoals {
		p.NewGoals[i].Evaluation = cloneNativeSourceGoalEvaluation(p.NewGoals[i].Evaluation)
		p.NewGoals[i].SettlementValue = copyMapValue(p.NewGoals[i].SettlementValue)
	}
	p.Work = cloneNativeSourceSchedulerWork(p.Work)
	p.InitialSquadBirths = cloneNativeSourceInitialSquadBirthArchive(p.InitialSquadBirths)
	return p
}
func cloneNativeSourceScheduler(p *NativeSourceSchedulerState) *NativeSourceSchedulerState {
	if p == nil {
		return nil
	}
	return cloneSchedulerSlots(p, nil)
}

func clonePositionGoalScheduler(p *NativeSourceSchedulerState, selected int) (*NativeSourceSchedulerState, uint32) {
	changed := uint32(1) << selected
	next := cloneSchedulerSlots(p, &changed)
	return next, changed
}

func cloneSchedulerSlots(p *NativeSourceSchedulerState, changed *uint32) *NativeSourceSchedulerState {
	next := *p
	next.NeededTransport = slices.Clone(p.NeededTransport)
	next.Slots = slices.Clone(p.Slots)
	for i := range next.Slots {
		next.Slots[i] = cloneNativeSourceSchedulerSlot(p.Slots[i])
		if changed != nil && *changed&(1<<i) == 0 && !reflect.DeepEqual(&next.Slots[i], &p.Slots[i]) {
			*changed |= 1 << i
		}
	}
	return &next
}
func newBoundedNativeSourceScheduler(goalIDs []string) (*NativeSourceSchedulerState, error) {
	work := newNativeSourceSchedulerWork(goalIDs...)
	if err := work.admitWire(); err != nil {
		return nil, err
	}
	p := &NativeSourceSchedulerState{NeededTransport: make([]int32, rules.OriginalMaxPlayers), Version: rules.NativeSourceSchedulerVersion, NextGoalSequence: 1, Slots: make([]NativeSourceSchedulerSlot, rules.OriginalMaxPlayers)}
	for i := range p.Slots {
		p.Slots[i] = NativeSourceSchedulerSlot{InitialSquadBirths: newNativeSourceInitialSquadBirthArchive(), Work: cloneNativeSourceSchedulerWork(work), Goals: []NativeSourceGoal{}, NewGoals: []NativeSourceGoal{}}
	}
	return p, nil
}
func nativePositionGoalDefinition(program *rules.OriginalAIProgram, id string, callback NativeSourceCallbackKind) (rules.OriginalAIRecordView, bool) {
	record, known := program.RecordView("Goal", id)
	if !known || record.ID != id {
		return record, false
	}
	targets := record.Values("TargetType")
	switch callback {
	case NativeSourceCallbackCreateCityGoals:
		return nativeOwnerCityGoalDefinition(program, id)
	case NativeSourceCallbackExploreTargets:
		return record, slices.Contains(targets, "Unexplored")
	case NativeSourceCallbackSettleTargets:
		return record, slices.Contains(targets, "SettleLand") || slices.Contains(targets, "SettleSea")
	case NativeSourceCallbackMiscTargets:
		return record, slices.Contains(targets, "GoodyHut") || slices.Contains(targets, "ChokePoint")
	}
	return record, false
}

// Event-entry readers follow a complete turn admission. The same numeric
// readers used in a new trial or after a writer must validate independently.
// Never store this distinction on a session or expose it to borrowed code.
type schedulerInputRead bool

const (
	schedulerNeedsCheck     schedulerInputRead = false
	schedulerAlreadyChecked schedulerInputRead = true
)

func (read schedulerInputRead) check(ctx context.Context, state State, r *rules.RuntimeRules) error {
	if read == schedulerAlreadyChecked && ctx == context.Background() {
		return nil
	}
	return validateNativeSourceSchedulerState(state, r)
}

func validateNativeSourceSchedulerState(s State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeSourceSchedulerState()
}

func (read *participantValidationRead) validateNativeSourceSchedulerState() error {
	return read.validateSchedulerAfterSlotWrites(nil)
}

// Only classified detached writers supply a slot mask. A mask includes actual
// writes and live dependencies; lifetime/uniqueness joins still run for all
// goal rows in source order.
func (read *participantValidationRead) validateSchedulerAfterSlotWrites(changed *uint32) error {
	_, err := read.validateSchedulerSlots(false, changed)
	return err
}

func (read *participantValidationRead) validateSchedulerSlots(closed bool, changed *uint32) (captureGoalRows bool, err error) {
	s, r := *read.state, read.runtime
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return false, nil
	}
	p := s.NativeSourceTurn.Scheduler
	if r == nil || r.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || r.NativeController == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != rules.NativeSourceSchedulerVersion || p.NextGoalSequence == 0 || len(p.Slots) != rules.OriginalMaxPlayers {
		return false, fmt.Errorf("invalid native source scheduler header")
	}
	if s.NativeSourceTurn.Events == nil && p.NextGoalSequence != 1 {
		return false, ErrNativeSourceFrameUnavailable
	}
	if s.AIControl != nil {
		for _, work := range s.AIControl.Players {
			var root map[string]json.RawMessage
			if err := json.Unmarshal(work.Data, &root); err != nil {
				return false, err
			}
			for key := range root {
				if strings.EqualFold(key, "scheduler_runtime") {
					return false, fmt.Errorf("native source scheduler cannot import observer scheduler authority")
				}
			}
		}
	}
	if p.NeededTransport != nil {
		if len(p.NeededTransport) != rules.OriginalMaxPlayers {
			return false, fmt.Errorf("source needed-transport cache requires32 slots")
		}
		for _, n := range p.NeededTransport {
			if n != 0 {
				// Only actual Squad_Strength construction is joined so far.
				// Match_Resources needed-strength writers must be ported before
				// positive historical cache values become admissible.
				return false, fmt.Errorf("positive source needed-transport writer unavailable")
			}
		}
	}
	if err := validateNativeSourceInitialSquadBirths(s, r); err != nil {
		return false, err
	}
	var cursors schedulerRowCursors
	// Publish only indexed borrows to parallel readers; never share a writable actor map.
	for _, player := range s.Players {
		if i := player.NativeIndex; i != nil && *i >= 0 && *i < len(cursors) {
			cursors[*i] = read.actors[player.ID]
		}
	}
	var matchedGoals bool
	switch {
	case closed && read.slotCertificates != nil:
		matchedGoals, err = read.slotCertificates.scan(read, &cursors)
	case closed:
		err = read.scanClosedDispatchSlots(&cursors)
	case changed != nil:
		err = validateSchedulerWriterSlots(s, r, *changed)
	default:
		err = read.scanNativeSourceSchedulerWork(&cursors)
	}
	if err != nil {
		return false, err
	}
	for _, c := range cursors {
		if c != nil {
			read.remember(c)
		}
	}
	if matchedGoals && read.slotCertificates.goalRows.matchesLiveInputs(read) {
		return false, nil
	}
	if err := read.validateNativeSchedulerGoalRows(&cursors); err != nil {
		return false, err
	}
	return matchedGoals, nil
}

// A scheduler has bounded live goals, but its lifetime counter need not
// be dense or fit in an int. Never allocate based on NextGoalSequence.
type sourceGoalSequenceSet struct {
	dense  [maxNativeSourceGoals / 64]uint64
	sparse map[uint64]struct{}
}

func (s *sourceGoalSequenceSet) add(id uint64) bool {
	if word := id / 64; word < uint64(len(s.dense)) {
		mask := uint64(1) << (id % 64)
		if s.dense[word]&mask != 0 {
			return false
		}
		s.dense[word] |= mask
		return true
	}
	if _, ok := s.sparse[id]; ok {
		return false
	}
	if s.sparse == nil {
		s.sparse = make(map[uint64]struct{})
	}
	s.sparse[id] = struct{}{}
	return true
}

func validateNativeSchedulerGoalRows(s State, r *rules.RuntimeRules, cursors *schedulerRowCursors) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeSchedulerGoalRows(cursors)
}

func (read *participantValidationRead) validateNativeSchedulerGoalRows(cursors *schedulerRowCursors) error {
	s := *read.state
	p := s.NativeSourceTurn.Scheduler
	program, err := read.verifiedProgram()
	if err != nil {
		return err
	}
	catalog := newSchedulerCatalogScan(program)
	var seen sourceGoalSequenceSet
	cityGoals := map[struct {
		serial            uint64
		actor, city, kind string
	}]bool{}
	count := 0
	for index, slot := range p.Slots {
		// A verified origin belongs to one slot, never to a later frontier.
		var cursor *NativeParticipantCursor
		if cursors != nil {
			cursor = cursors[index]
		}
		if slot.Goals == nil || slot.NewGoals == nil {
			return fmt.Errorf("unknown native scheduler goal class")
		}
		groups := [][]NativeSourceGoal{slot.Goals, slot.NewGoals}
		if slot.FieldObjective != nil {
			groups = append(groups, []NativeSourceGoal{*slot.FieldObjective})
		}
		for groupIndex, group := range groups {
			previous := uint64(0)
			for row := range group {
				goal := &group[row]
				if groupIndex == 1 && goal.Sequence <= previous {
					return fmt.Errorf("source pending goals lost insertion order")
				}
				previous = goal.Sequence
				if s.NativeSourceTurn.Events == nil {
					return ErrNativeSourceFrameUnavailable
				}
				count++
				if count > maxNativeSourceGoals || goal.Sequence == 0 || goal.Sequence >= p.NextGoalSequence || !seen.add(goal.Sequence) {
					return fmt.Errorf("invalid native source goal lifetime/size")
				}
				ref := goal.Created
				if goal.SettlementValue != nil {
					value := *goal.SettlementValue
					if ref.Callback != NativeSourceCallbackSettleTargets || math.IsNaN(value) || math.IsInf(value, 0) || value < math.MinInt32 || value > math.MaxInt32 {
						return fmt.Errorf("unbound source settlement score")
					}
				} else if goal.SettlementEstimated {
					return fmt.Errorf("unknown settlement score marked estimated")
				}
				cityOrigin := ref.EventKind == NativeSourceEventCreateCity && ref.Callback == NativeSourceCallbackCreateCityGoals
				if cityOrigin {
					if !physicalBodyToken(goal.TargetCityID) || goal.TargetCityID != ref.SubjectID {
						return fmt.Errorf("source city goal lost target origin")
					}
					key := struct {
						serial            uint64
						actor, city, kind string
					}{ref.EventSerial, ref.Actor, goal.TargetCityID, goal.TypeID}
					if cityGoals[key] {
						return fmt.Errorf("duplicate source city goal origin")
					}
					cityGoals[key] = true
				} else if goal.TargetCityID != "" {
					return fmt.Errorf("position goal has city origin")
				}
				// Position goals commonly share one creation event. The preceding
				// row passed definition, topology, actor/slot and writer chronology
				// checks on this exact read. Lifetime, order, score and bounds are
				// still per row. City and field objectives keep their distinct joins.
				if row > 0 && !cityOrigin && groupIndex != 2 && goal.TargetArmyID == "" {
					prev := &group[row-1]
					if prev.TypeIndex == goal.TypeIndex && prev.TypeID == goal.TypeID && prev.Created == ref {
						if err := validateGoalCoordinates(s, goal); err != nil {
							return err
						}
						continue
					}
				}
				definition, known := catalog.position(goal.TypeID, ref.Callback)
				if groupIndex == 2 {
					field, present := program.Record("Goal", goal.TypeID)
					known = present && nativeFieldAttackDefinition(field) && physicalBodyToken(goal.TargetArmyID) && goal.Evaluation == nil && goal.SettlementValue == nil && goal.TargetCityID == "" && ref.Callback == NativeSourceCallbackMiscTargets
				} else if goal.TargetArmyID != "" {
					return ErrNativeSourceFrameUnavailable
				}
				if !known || definition.Ordinal != goal.TypeIndex {
					return fmt.Errorf("native source goal lost pinned target definition")
				}
				if s.Topology == nil {
					return ErrNativeSourceFrameUnavailable
				}
				if err := s.Topology.Validate(); err != nil {
					return err
				}
				if err := validateGoalCoordinates(s, goal); err != nil {
					return err
				}
				player, exists := playerByIDValue(s, ref.Actor)
				if !exists || player.NativeIndex == nil || *player.NativeIndex != index {
					return fmt.Errorf("native source goal assigned to another source slot")
				}
				if cursor == nil || cursor.PlayerID != ref.Actor {
					cursor, err = read.cursor(ref.Actor)
					if err != nil {
						return ErrNativeSourceFrameUnavailable
					}
				}
				if cursor == nil || cursor.SourceRound == nil {
					return ErrNativeSourceFrameUnavailable
				}
				ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
				if !known || ref.CallbackOrdinal != ordinal || (!cityOrigin && ref.EventKind != NativeSourceEventBeginTurn) || ref.Actor != ref.EventActor || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != s.Rules.ContentHash || ref.ProgramHash != program.ContentHash() || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
					return fmt.Errorf("unbound source scheduler goal origin")
				}
				if ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > s.Phase.Turn || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation {
					return fmt.Errorf("invalid source scheduler goal chronology")
				}
			}
		}
	}
	return nil
}

func validateGoalCoordinates(s State, goal *NativeSourceGoal) error {
	if goal.X < 0 || goal.Y < 0 || goal.X >= s.Topology.Width || goal.Y >= s.Topology.Height {
		return fmt.Errorf("native source goal outside public world")
	}
	return nil
}

func OwnNativeSourceScheduler(s State, actor string) (*NativeSourceSchedulerSlot, bool, error) {
	if s.NativeSourcePreflight {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, false, err
	}
	if err := validateNativeSourceTurn(s, r); err != nil {
		return nil, false, err
	}
	player, known := playerByIDValue(s, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil, false, nil
	}
	slot := cloneNativeSourceSchedulerSlot(s.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex])
	return &slot, true, nil
}
func (read targetCallbackRead) activeGoalCount(session *nativeSourceResolutionSession, typeID string) (int, error) {
	s, actor := *session.state, session.actor
	if !read.uninterrupted {
		if err := validateNativeSourceSchedulerState(s, session.runtime); err != nil {
			return 0, err
		}
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, known := playerByIDValue(s, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return 0, ErrNativeSourceFrameUnavailable
	}
	count := 0
	for _, goal := range s.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		if goal.TypeID == typeID {
			count++
		}
	}
	return count, nil
}

// Scheduler::Add_New_Goal916 ONLY appends to m_new_goals. It neither activates
// a class, deduplicates, bids, executes bodies nor changes CountGoalsOfType.
func (s *nativeSourceResolutionSession) appendSourcePositionGoals(read targetCallbackRead, inputs []NativeSourcePositionGoal) error {
	ownedInputs := slices.Clone(inputs)
	for i := range ownedInputs {
		ownedInputs[i].SettlementValue = copyMapValue(inputs[i].SettlementValue)
	}
	inputs = ownedInputs
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.state.NativeSourceTurn.Scheduler == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := read.ref
	if !read.uninterrupted {
		actual, pinned, err := currentSourceReferenceAndRules(*s.state, s.actor, ref.Callback)
		if err != nil || actual != ref {
			return ErrNativeSourceFrameUnavailable
		}
		read.pinned = pinned
	}
	if ref.Callback != NativeSourceCallbackExploreTargets && ref.Callback != NativeSourceCallbackSettleTargets && ref.Callback != NativeSourceCallbackMiscTargets {
		return ErrNativeSourceFrameUnavailable
	}
	if !read.uninterrupted {
		if err := read.checkSessionScheduler(s); err != nil {
			return err
		}
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.NativeIndex == nil {
		return ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Scheduler
	if len(inputs) > maxNativeSourceGoals || uint64(len(inputs)) > math.MaxUint64-p.NextGoalSequence {
		return fmt.Errorf("native source goal lifetime exhausted")
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	candidate := *s.state
	var changed *uint32
	if read.uninterrupted && s.ctx == context.Background() && read.pinned != nil && rules.EqualRuntimeRules(read.pinned, s.runtime) {
		// The callback admitted exactly this world before target observation.
		// Its private copy may normalize history even outside the appended slot.
		prior := s.state.NativeSourceTurn
		header := cloneSourceTurnWithoutScheduler(prior)
		before := *prior
		before.Scheduler = nil
		var slots uint32
		header.Scheduler, slots = clonePositionGoalScheduler(prior.Scheduler, *player.NativeIndex)
		candidate.NativeSourceTurn = header
		saved := *header
		saved.Scheduler = nil
		if reflect.DeepEqual(before, saved) {
			changed = &slots
		}
	} else {
		candidate.NativeSourceTurn = cloneNativeSourceTurn(s.state.NativeSourceTurn)
	}
	registry := candidate.NativeSourceTurn.Scheduler
	for _, input := range inputs {
		if err := s.pollContext(); err != nil {
			return err
		}
		definition, known := nativePositionGoalDefinition(program, input.TypeID, ref.Callback)
		if !known {
			return fmt.Errorf("unsupported native position goal target")
		}
		row := NativeSourceGoal{Sequence: registry.NextGoalSequence, TypeID: definition.ID, TypeIndex: definition.Ordinal, X: input.X, Y: input.Y, Created: ref, SettlementValue: copyMapValue(input.SettlementValue), SettlementEstimated: input.SettlementEstimated}
		registry.NextGoalSequence++
		slot := &registry.Slots[*player.NativeIndex]
		slot.NewGoals = append(slot.NewGoals, row)
	}
	validator := participantValidationRead{state: &candidate, runtime: s.runtime}
	if err := validator.validateSchedulerAfterSlotWrites(changed); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}
