package engine

import (
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The slot validator consumes its own Work but can look up other actors and
// their initial births. Do not project the rest of the registry away. Retain
// current proposal, FIFO, physical and participant checks for any unclassified
// difference; a normalized Work is dirty even at the same revision.
func fifoTrialSlotWrites(before, next State, missing uint32) (uint32, bool) {
	return compareFIFOTrialSlots(before, next, missing, 0)
}

// equalRows is nonzero only while freezing a certificate, for rows just
// compared in full and carried from the preceding private validation image.
func compareFIFOTrialSlots(before, next State, missing, equalRows uint32) (uint32, bool) {
	old, h := before.NativeSourceTurn, next.NativeSourceTurn
	if old == nil || h == nil || old.Scheduler == nil || h.Scheduler == nil || len(old.Scheduler.Slots) != rules.OriginalMaxPlayers || len(h.Scheduler.Slots) != rules.OriginalMaxPlayers || before.NativeSourcePreflight || next.NativeSourcePreflight || before.NativePhysicalOrderError != nil || next.NativePhysicalOrderError != nil {
		return 0, false
	}
	a, b := *old, *h
	a.Scheduler, b.Scheduler = nil, nil
	var clockDirty uint32
	if slotClockAdvance(before, next) {
		clockDirty = fifoWitnessSlots(old)
		// The Director is admitted on the raw turn before any slots. Its
		// queue/held/end actions are not scheduler work inputs.
		a.Director = b.Director
		a.Stage, a.Generation, a.EnteredRevision, a.EnteredSequence = b.Stage, b.Generation, b.EnteredRevision, b.EnteredSequence
		e, f := *a.Events, *b.Events
		e.Consumed, e.Current, e.Queue, e.NextSerial, e.Pause = f.Consumed, f.Current, f.Queue, f.NextSerial, f.Pause
		a.Events = &e
	}
	if !sameSlotValue(&a, &b) {
		return 0, false
	}
	var changedActors uint32
	if !sameSlotAccounts(before, next, &changedActors) || !sameSlotDiplomacy(before, next, &changedActors) {
		return 0, false
	}
	before.Nations, before.Cities = next.Nations, next.Cities
	before.NativeDiplomacy = next.NativeDiplomacy
	before.NativeSourceTurn, next.NativeSourceTurn = nil, nil
	// A different Army always takes the full, ordered slot scan. Detect it
	// before traversing the tile grid, not after.
	if !sameSlotValue(before.Armies, next.Armies) {
		return 0, false
	}
	before.Armies, next.Armies = nil, nil
	// A carried private tile slice was compared in full when it was kept.
	if len(before.Tiles) != 0 && len(before.Tiles) == len(next.Tiles) && &before.Tiles[0] == &next.Tiles[0] {
		before.Tiles, next.Tiles = nil, nil
	}
	if !sameCodecWorld(before, next) {
		return 0, false
	}
	dirty, ok := comparedSlotWork(old.Scheduler, h.Scheduler, equalRows)
	if !ok {
		return 0, false
	}
	next.NativeSourceTurn = h
	return combatCursorSlots(next, changedActors, dirty|clockDirty|missing), true
}

func (s *nativeSourceResolutionSession) fifoTrialReference(kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	if a := s.callbackDispatchAdmission(); a.ownsSlotRead() {
		return s.dispatchReference(kind)
	}
	return CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
}

// Frozen validator inputs, never supplied to a writer, a policy, or a State
// read. The codec may change some slots: those slots get no certificate.
type schedulerSlotCertificates struct {
	goalRows *schedulerGoalRowProof
	world    *State
	runtime  *rules.RuntimeRules
	missing  uint32
}

func comparedSlotWork(old, next *NativeSourceSchedulerState, equalRows uint32) (uint32, bool) {
	a, b := *old, *next
	a.Slots, b.Slots = nil, nil
	if !samePhysicalValue(reflect.ValueOf(&a), reflect.ValueOf(&b)) {
		return 0, false
	}
	var changed uint32
	for i, x := range old.Slots {
		if equalRows&(1<<i) != 0 {
			continue
		}
		y := next.Slots[i]
		if !sameSlotValue(x.Work, y.Work) || !sameSlotGoals(x.Goals, y.Goals) || !sameSlotGoals(x.NewGoals, y.NewGoals) {
			changed |= 1 << i
		}
		x.Work, y.Work = nil, nil
		x.Goals, y.Goals, x.NewGoals, y.NewGoals = nil, nil, nil, nil
		if !samePhysicalValue(reflect.ValueOf(&x), reflect.ValueOf(&y)) {
			return 0, false
		}
	}
	return changed, true
}

// The bool is an exact comparison of the complete ordered goal registry to
// the frozen slots, not evidence that goal validation ever succeeded.
func (c *schedulerSlotCertificates) scan(read *participantValidationRead, cursors *schedulerRowCursors) (bool, error) {
	state := *read.state
	if !slotCertificateEligible(state) {
		return false, read.scanClosedDispatchSlots(cursors)
	}
	state = slotValidationInputs(state)
	if c.world != nil && rules.EqualRuntimeRules(c.runtime, read.runtime) {
		if dirty, ok := fifoTrialSlotWrites(*c.world, state, c.missing); ok {
			if err := validateSchedulerWriterSlots(*read.state, read.runtime, dirty); err != nil {
				return false, err
			}
			return matchDirtySlotGoals(*c.world, state, dirty), nil
		}
	}
	if err := read.scanClosedDispatchSlots(cursors); err != nil {
		return false, err
	}
	if !c.refresh(state, read.runtime) {
		return false, nil
	}
	return matchDirtySlotGoals(*c.world, state, c.missing), nil
}

func slotValidationInputs(state State) State {
	state.AIObservationTrace = nil
	// These produced histories are never read by slot validation. In particular
	// keep physical membership, FOG, city sight and actual work CAS intact.
	state.RetailRNG, state.Notifications, state.Pollution, state.NativeObserverLifecycle, state.NativeLifecycleJournal = nil, nil, nil, nil, nil
	return state
}

// A human Sort without its successor depends on the unique ProcessMatches
// witness in Current + Queue, not on NextSerial alone. Check the predecessor
// link used by nativeSourceHumanSortHistoryLinks, including foreign slots.
func fifoWitnessSlots(old *NativeSourceTurnState) uint32 {
	dirty := generationDependentSlots(old)
	for i, slot := range old.Scheduler.Slots {
		w := slot.Work
		if w != nil && w.HumanSort != nil && w.Matching != nil && w.HumanSort.PreviousDigest == w.Matching.Digest {
			dirty |= 1 << i
		}
	}
	return dirty
}

// Only historical upper bounds can advance without a read. The concrete turn
// (including callback arguments and duplicate serials) still passes through
// before/after-scheduler admission in its original diagnostic order. Keep
// PlayerBegin's transient cursor, army births and unclassified events cold.
func slotClockAdvance(before, next State) bool {
	a, b := before.NativeSourceTurn, next.NativeSourceTurn
	if !slotClockFrontier(before) || !slotClockFrontier(next) {
		return false
	}
	return a.Actor == b.Actor && a.Turn == b.Turn && b.Generation >= a.Generation && b.Events.NextSerial >= a.Events.NextSerial
}

func slotClockFrontier(state State) bool {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Queue == nil || len(h.Events.Queue) > MaxNativeSourceEvents || !schedulerFIFOWithoutProposals(state) {
		return false
	}
	f := h.Events
	if h.Actor != f.SelectedActor || h.Turn != state.Phase.Turn || f.Combat != nil {
		return false
	}
	eligible := func(e NativeSourceEvent) bool {
		return e.Actor == h.Actor && e.Turn == h.Turn && e.Serial > 0 && e.Serial < f.NextSerial && slotClockEvent(e)
	}
	switch h.Stage {
	case NativeSourceStageCallback:
		e := f.Current
		if e == nil || !eligible(*e) || (f.Pause != "" && f.Pause != NativeSourcePauseAwaitCommand) || e.CallbackFrameGeneration != h.Generation {
			return false
		}
		ordinal, ok := nativeSourceCallbackOrdinal(e.Kind, e.Callback)
		if !ok || ordinal != e.CallbackOrdinal {
			return false
		}
	case NativeSourceStageDispatch:
		if f.Current != nil || f.Pause != "" {
			return false
		}
	default:
		return false
	}
	for _, e := range f.Queue {
		if !eligible(e) || e.Callback != "" || e.CallbackOrdinal != 0 || e.CallbackFrameGeneration != 0 {
			return false
		}
	}
	return true
}

func slotClockEvent(e NativeSourceEvent) bool {
	switch e.Kind {
	case NativeSourceEventBeginTurn:
		return e.Callback != "" && e.Callback != NativeSourceCallbackPlayerBegin
	case NativeSourceEventEndTurn, NativeSourceEventProcessMatches,
		NativeSourceEventMoveOrder, NativeSourceEventMoveArmy, NativeSourceEventMoveUnits,
		NativeSourceEventEntrenchOrder, NativeSourceEventEntrenchUnit,
		NativeSourceEventNextStrategicState, NativeSourceEventNextDiplomaticState, NativeSourceEventBeginScheduler,
		NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience, NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn, NativeSourceEventComputeMotivations,
		NativeSourceEventBeginAllCities, NativeSourceEventCityPreProduction, NativeSourceEventBeginProduction,
		NativeSourceEventCityBegin, NativeSourceEventBuildFront, NativeSourceEventBeginSupport,
		NativeSourceEventBeginImprovements, NativeSourceEventUnitVision, NativeSourceEventCityVision,
		NativeSourceEventBeginAgreements, NativeSourceEventResetMovement, NativeSourceEventAttemptRevolt,
		NativeSourceEventBeginEndGame, NativeSourceEventBeginUnit, NativeSourceEventBeginArmy,
		NativeSourceEventBeginTurnExecute, NativeSourceEventBeginGovernment, NativeSourceEventFinishBegin,
		NativeSourceEventFinishBuildPhase, NativeSourceEventStartNegotiations, NativeSourceEventStartMovePhase,
		NativeSourceEventAIFinishBegin:
		return true
	default:
		return false
	}
}

// Economic callbacks update many retained accounts, but scheduler/cursor
// validation reads country turnover, not treasury or happiness; city reads
// join position/identity, physical sight, size, and pending unit births.
func sameSlotAccounts(a, b State, changed *uint32) bool {
	if len(a.Nations) != len(b.Nations) || len(a.Cities) != len(b.Cities) {
		return false
	}
	for i, x := range a.Nations {
		y := b.Nations[i]
		if !sameSlotValue(x.NativeParticipant, y.NativeParticipant) {
			markNationSlots(a.Players, x.ID, changed)
		}
		x.NativeParticipant = y.NativeParticipant
		x.Gold = y.Gold
		x.ResearchProgress = y.ResearchProgress
		if x.NativeEconomy != nil && y.NativeEconomy != nil {
			if !sameSlotValue(x.NativeEconomy.TurnFlags, y.NativeEconomy.TurnFlags) {
				markNationSlots(a.Players, x.ID, changed)
			}
			x.NativeEconomy = y.NativeEconomy
		}
		if !sameSlotValue(&x, &y) {
			return false
		}
	}
	for i, x := range a.Cities {
		y := b.Cities[i]
		x.ProductionBaseline = y.ProductionBaseline
		x.StoredProduction = y.StoredProduction
		if x.NativeEconomy != nil && y.NativeEconomy != nil {
			p, q := x.NativeEconomy, y.NativeEconomy
			if p.CityID != q.CityID || p.OwnerID != q.OwnerID || p.RulesHash != q.RulesHash || !sameSlotValue(p.Vision, q.Vision) || !sameSlotValue(p.Size, q.Size) || (p.TurnState == nil) != (q.TurnState == nil) || p.TurnState != nil && !sameSlotValue(p.TurnState.UnitBuild, q.TurnState.UnitBuild) {
				return false
			}
			x.NativeEconomy = q
		}
		if !sameSlotValue(&x, &y) {
			return false
		}
	}
	return true
}
func sameSlotValue[T any](a, b T) bool {
	return samePhysicalValue(reflect.ValueOf(a), reflect.ValueOf(b))
}

// A goal lookup by actor must resolve to the slot being certified. Transient
// CreatedArmy can also look into a different owner's active Move; never
// issue a receipt with that trace installed.
func slotCertificateEligible(s State) bool {
	if t := s.AIObservationTrace; t != nil && (t.matchedRuinArmy != nil || len(t.annualBarbarianBirths) != 0 || t.nuclearExecution != nil || t.nativeReplyDate != nil) {
		return false
	}
	var used uint32
	for i, p := range s.Players {
		for _, q := range s.Players[:i] {
			if p.ID == q.ID {
				return false
			}
		}
		if p.NativeIndex == nil {
			continue
		}
		n := *p.NativeIndex
		if n < 0 || n >= rules.OriginalMaxPlayers || used&(1<<n) != 0 {
			return false
		}
		used |= 1 << n
	}
	return true
}
func sameSlotGoals(a, b []NativeSourceGoal) bool {
	if len(a) != len(b) || (a == nil) != (b == nil) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	for i, x := range a {
		y := b[i]
		p, q := x.Evaluation, y.Evaluation
		x.Evaluation, y.Evaluation = nil, nil
		if x != y && !sameSlotValue(&x, &y) {
			return false
		}
		if p != q && (p == nil || q == nil || p.Explore == nil || q.Explore == nil || !sameTypedExploreEvaluation(p, q)) && !sameSlotValue(p, q) {
			return false
		}
	}
	return true
}

// Preserve independently frozen unchanged fields on a live-input miss. Never
// install the current writer in the certificate, even when it compares equal.
func (c *schedulerSlotCertificates) refresh(state State, r *rules.RuntimeRules) bool {
	pinned, err := readOnlyRuntimeForState(state)
	if err != nil || !rules.EqualRuntimeRules(pinned, r) {
		return false
	}
	input := state
	h := *input.NativeSourceTurn
	registry := *h.Scheduler
	h.Scheduler = nil
	input.NativeSourceTurn = &h
	armyRow := -1
	var reused []batchField
	var nations validationAccountRows[Nation]
	var cities validationAccountRows[City]
	if c.world != nil {
		current, prev := reflect.ValueOf(&input).Elem(), reflect.ValueOf(*c.world)
		for _, f := range batchFields {
			if f.name == "native_source_turn" {
				continue
			}
			a, b := current.Field(f.index), prev.Field(f.index)
			var equal bool
			switch f.name {
			case "nations":
				nations, equal = projectValidationAccountRows(&input.Nations, c.world.Nations)
			case "cities":
				cities, equal = projectValidationAccountRows(&input.Cities, c.world.Cities)
			case "tiles":
				equal = sameCodecWorld(State{Tiles: input.Tiles}, State{Tiles: c.world.Tiles})
			default:
				equal = samePhysicalValue(a, b)
			}
			if equal {
				a.SetZero()
				reused = append(reused, f)
			} else if f.name == "armies" {
				armyRow = changedCertificateArmy(c.world.Armies, state.Armies)
			}
		}
	}
	if armyRow >= 0 {
		input.Armies = state.Armies[armyRow : armyRow+1]
	}
	frozen, err := copyOwnedStateFields(input)
	if err != nil {
		return false
	}
	nations.restore(&frozen.Nations)
	cities.restore(&frozen.Cities)
	if armyRow >= 0 {
		row := frozen.Armies[0]
		frozen.Armies = slices.Clone(c.world.Armies)
		frozen.Armies[armyRow] = row
	}
	if len(reused) > 0 {
		raw := reflect.ValueOf(&state).Elem()
		out, prev := reflect.ValueOf(&frozen).Elem(), reflect.ValueOf(*c.world)
		for _, f := range reused {
			value := prev.Field(f.index)
			out.Field(f.index).Set(value)
			if armyRow >= 0 {
				// The input field matched this private value before copying.
				// Reuse that comparison in the codec/missing-slot check too.
				raw.Field(f.index).Set(value)
			}
		}
	}
	registry.NeededTransport = slices.Clone(registry.NeededTransport)
	registry.Slots = make([]NativeSourceSchedulerSlot, len(registry.Slots))
	frozen.NativeSourceTurn.Scheduler = &registry
	var equalRows uint32
	for i, row := range state.NativeSourceTurn.Scheduler.Slots {
		var prev *NativeSourceSchedulerSlot
		if c.world != nil {
			prev = &c.world.NativeSourceTurn.Scheduler.Slots[i]
		}
		image, unchanged, err := freezeSlotForValidation(row, prev)
		if err != nil {
			return false
		}
		registry.Slots[i] = image
		if unchanged {
			equalRows |= 1 << i
		}
	}
	if missing, ok := compareFIFOTrialSlots(state, frozen, 0, equalRows); ok {
		c.world, c.runtime, c.missing = &frozen, pinned, missing
		c.goalRows = nil
		return true
	}
	return false
}

// Recognize a single in-place Begin, move-order or entrench writer. This is
// an ownership proof for freezing after a full scan, never a slot read mask.
func changedCertificateArmy(old, next []Army) int {
	if len(old) != len(next) {
		return -1
	}
	changed := -1
	for i, a := range old {
		b := next[i]
		if sameSlotValue(a, b) {
			continue
		}
		if changed >= 0 || a.NativeBegin == nil || b.NativeBegin == nil || a.NativeBegin.Version != nativeArmyBeginVersion {
			return -1
		}
		if (a.NativeOrders != nil && !nativeArmyOrdersKnownEmpty(a)) || (b.NativeOrders != nil && !nativeArmyOrdersKnownEmpty(b)) {
			return -1
		}
		x, y := *a.NativeBegin, *b.NativeBegin
		x.ExecutedThisTurn, x.Entrench = y.ExecutedThisTurn, y.Entrench
		a.NativeBegin, a.NativeOrders = b.NativeBegin, b.NativeOrders
		if !sameSlotValue(&x, &y) || !sameSlotValue(&a, &b) {
			return -1
		}
		changed = i
	}
	return changed
}

// Reuse only independently owned validator inputs. A change to active Work
// does not require encoding the retained goals (or vice versa). Nothing in
// this image may be published to a writer: spare capacity is not compared.
func freezeSlotForValidation(row NativeSourceSchedulerSlot, prev *NativeSourceSchedulerSlot) (NativeSourceSchedulerSlot, bool, error) {
	var goals, queued, work bool
	if prev != nil {
		goals = sameSlotGoals(row.Goals, prev.Goals)
		queued = sameSlotGoals(row.NewGoals, prev.NewGoals)
		work = sameSlotValue(row.Work, prev.Work)
		if goals && queued && work {
			a, b := row, *prev
			a.Goals, a.NewGoals, a.Work = nil, nil, nil
			b.Goals, b.NewGoals, b.Work = nil, nil, nil
			if sameSlotValue(&a, &b) {
				return *prev, true, nil
			}
		}
		if goals {
			row.Goals = []NativeSourceGoal{}
		}
		if queued {
			row.NewGoals = []NativeSourceGoal{}
		}
		if work {
			row.Work = nil
		}
	}
	v, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(row))
	if err != nil {
		return NativeSourceSchedulerSlot{}, false, err
	}
	out := v.Interface().(NativeSourceSchedulerSlot)
	if goals {
		out.Goals = prev.Goals
	}
	if queued {
		out.NewGoals = prev.NewGoals
	}
	if work {
		out.Work = prev.Work
	}
	return out, false, nil
}

func markNationSlots(players []Player, nation string, changed *uint32) {
	for _, p := range players {
		if p.NationID == nation {
			if p.NativeIndex == nil {
				*changed = ^uint32(0)
			} else {
				*changed |= 1 << *p.NativeIndex
			}
		}
	}
}

// validateAgentDeaths reads the attacking callback's independently validated
// cursor in addition to the owner's. This includes its TurnFlags and policy
// history. Do not narrow changes to just the country currently executing.
func combatCursorSlots(s State, changed, dirty uint32) uint32 {
	dirty |= changed
	if changed == 0 {
		return dirty
	}
	for i, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if dirty&(1<<i) != 0 || slot.Work == nil {
			continue
		}
		// Let ordered slot validation reject oversized history at its usual position.
		if len(slot.Work.AgentDeaths) > maxNativeSourceGoals {
			dirty |= 1 << i
			continue
		}
		for _, d := range slot.Work.AgentDeaths {
			if d.Callback.Callback != NativeSourceCallbackCombatKill {
				continue
			}
			p, ok := playerByIDValue(s, d.Callback.Actor)
			if !ok || p.NativeIndex == nil || changed&(1<<*p.NativeIndex) != 0 {
				dirty |= 1 << i
				break
			}
		}
	}
	return dirty
}
func sameSlotDiplomacy(a, b State, changed *uint32) bool {
	if a.NativeDiplomacy == b.NativeDiplomacy {
		return true
	}
	if a.NativeDiplomacy == nil || b.NativeDiplomacy == nil {
		return false
	}
	p, q := *a.NativeDiplomacy, *b.NativeDiplomacy
	rows, other := p.Actors, q.Actors
	p.Actors, q.Actors = nil, nil
	if !sameSlotValue(&p, &q) || len(rows) != len(other) {
		return false
	}
	for i, x := range rows {
		y := other[i]
		if x.PlayerID != y.PlayerID {
			return false
		}
		if x.NativeIdentityHash == y.NativeIdentityHash && x.BirthTurn == y.BirthTurn && sameSlotValue(x.Incursion, y.Incursion) && sameSlotValue(x.PolicyCandidates, y.PolicyCandidates) {
			continue
		}
		owner, ok := playerByIDValue(a, x.PlayerID)
		if !ok || owner.NativeIndex == nil {
			return false
		}
		*changed |= 1 << *owner.NativeIndex
	}
	return true
}
