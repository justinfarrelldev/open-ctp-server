package engine

import (
	"math"

	"slices"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeSourceEntrenchUnit struct {
	ID       string `json:"id"`
	Serial   uint64 `json:"serial"`
	Consumed bool   `json:"consumed"`
}
type NativeSourceEntrench struct {
	Producer      NativeSourceCallbackReference `json:"producer"`
	Serial        uint64                        `json:"serial"`
	Units         []NativeSourceEntrenchUnit    `json:"units"`
	OrderConsumed bool                          `json:"order_consumed"`
}

func (p *NativeSourceEntrench) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEntrench
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Serial == 0 || next.Units == nil || len(next.Units) > maxArmySize {
		return ErrNativeSourceFrameUnavailable
	}
	*p = NativeSourceEntrench(next)
	return nil
}
func (p *NativeSourceEntrenchUnit) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEntrenchUnit
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if !physicalBodyToken(next.ID) || next.Serial == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	*p = NativeSourceEntrenchUnit(next)
	return nil
}
func cloneNativeSourceEntrench(p *NativeSourceEntrench) *NativeSourceEntrench {
	if p == nil {
		return nil
	}
	q := *p
	q.Units = slices.Clone(p.Units)
	return &q
}

// Closed ordinary final inputs: non-obsolete armies, including aircraft
// already at rest that must not receive EntrenchOrder. The producer
// separately proves that its preceding bombardment choice was evaluated.
func nativeSourceOrdinaryIdleFinalInputs(state State, actor string, ids []string, r *rules.RuntimeRules) error {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.FortifyTriggersEmpty == nil || !*state.NativeSourceTurn.FortifyTriggersEmpty || !nativeSourcePlayerScriptsExclude(r, "BeginTurnExecute") || !nativeSourceScriptsExcludeEvent(r, "EntrenchOrder") || !nativeSourceScriptsExcludeEvent(r, "EntrenchUnit") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return err
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	// Source's absent DisbandArmyCount is an uninitialized scalar; the existing
	// CTP-SCHEDULER exclusion is safe zero. Nonzero obsolete-unit execution is
	// not silently omitted: every actual member below must be non-obsolete.
	if raw, present := strategy.Scalar("DisbandArmyCount"); present {
		count, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || count < 0 || count > math.MaxInt16 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for _, id := range ids {
		a, known := armyByID(&state, id)
		if !known || a.OwnerID != actor || !nativeArmyOrdersKnownEmpty(*a) || a.NativeBegin == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, uid := range a.UnitIDs {
			u, known := unitByID(state, uid)
			if !known || u.OwnerID != actor || u.TransportID != "" || u.InSpace && !sourceOrbitalMember(state, *u, a) || u.NativeMovement == nil || u.NativeMovement.ResetFlags == nil {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			d, known := r.Unit(u.TypeID)
			if !known || d.OriginalClass == nil || d.OriginalClass.Nuclear || d.NativeBegin == nil {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			if !u.InSpace && (d.MaxFuel != 0 || d.NativeBegin.NoFuelThenCrash) {
				if len(a.UnitIDs) != 1 || !d.NativeBegin.NoFuelThenCrash || d.MaxFuel != u.MaxFuel || !sourceAircraftAtRest(state, *u, r) {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
			}
			for _, advance := range d.ObsoleteBy {
				if containsString(n.Advances, advance) {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
			}
		}
	}
	return nil
}
func (s *nativeSourceResolutionSession) queueNativeSourceEntrench(ref NativeSourceCallbackReference, armies []string, bombardChecked bool) error {
	if err := nativeSourceOrdinaryIdleFinalInputs(*s.state, s.actor, armies, s.runtime); err != nil {
		return err
	}
	for _, id := range armies {
		a, _ := armyByID(s.state, id)
		if !bombardChecked {
			for _, uid := range a.UnitIDs {
				u, _ := unitByID(*s.state, uid)
				d, _ := s.runtime.Unit(u.TypeID)
				if d.OriginalClass.CanBombard {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
			}
		}
		if len(a.UnitIDs) == 1 {
			u, _ := unitByID(*s.state, a.UnitIDs[0])
			if u.InSpace || sourceAircraftAtRest(*s.state, *u, s.runtime) {
				continue
			}
		}
		if p := a.NativeBegin.Entrench; p != nil {
			for _, child := range p.Units {
				if !child.Consumed {
					return ErrNativeSourceFrameUnavailable
				}
			}
			if !p.OrderConsumed {
				return ErrNativeSourceFrameUnavailable
			}
		}
		a.NativeBegin.Entrench = &NativeSourceEntrench{Producer: ref, Serial: s.state.NativeSourceTurn.Events.NextSerial, Units: []NativeSourceEntrenchUnit{}}
		if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventEntrenchOrder, Actor: s.actor, SubjectID: id}); err != nil {
			return err
		}
	}
	return nil
}
func nativeSourceEntrenchBinding(state State, e NativeSourceEvent) (*Army, *NativeSourceEntrench, int, error) {
	if e.Kind == NativeSourceEventEntrenchOrder {
		a, known := armyByID(&state, e.SubjectID)
		if !known || a.OwnerID != e.Actor || a.NativeBegin == nil || a.NativeBegin.Entrench == nil {
			return nil, nil, 0, ErrNativeSourceFrameUnavailable
		}
		p := a.NativeBegin.Entrench
		if p.Serial != e.Serial || p.OrderConsumed || p.Producer.Actor != e.Actor || p.Producer.FrameTurn != e.Turn || p.Producer.PlayerRound != e.PlayerRound || !nativeArmyOrdersKnownEmpty(*a) {
			return nil, nil, 0, ErrNativeSourceFrameUnavailable
		}
		return a, p, 0, nil
	}
	if e.Kind != NativeSourceEventEntrenchUnit {
		return nil, nil, 0, ErrNativeSourceFrameUnavailable
	}
	for i := range state.Armies {
		a := &state.Armies[i]
		if a.OwnerID != e.Actor || a.NativeBegin == nil || a.NativeBegin.Entrench == nil {
			continue
		}
		p := a.NativeBegin.Entrench
		for index, child := range p.Units {
			if child.Serial == e.Serial && child.ID == e.SubjectID && !child.Consumed && p.OrderConsumed && p.Producer.FrameTurn == e.Turn && p.Producer.PlayerRound == e.PlayerRound && containsString(a.UnitIDs, child.ID) {
				return a, p, index, nil
			}
		}
	}
	return nil, nil, 0, ErrNativeSourceFrameUnavailable
}
func (s *nativeSourceResolutionSession) runNativeSourceEntrench(f *physicalEventFork) error {
	trial := f.callbackTrial(s)
	check := s.check
	var err error
	var seed physicalForkSeed
	if trial == nil {
		if f != nil {
			*f = physicalEventFork{}
		}
		trial, check, err = s.actorCallbackTrial(actorArmies | actorUnits)
		if err != nil {
			return err
		}
		if f != nil && trial.state.NativeSourceTurn.Events.Current != nil && trial.state.NativeSourceTurn.Events.Current.Kind == NativeSourceEventEntrenchOrder {
			seed = seedPhysicalFork(armyEventWrites, *s.state, *trial.state)
		}
	}

	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	expected := NativeSourceCallbackEntrenchOrder
	if e.Kind == NativeSourceEventEntrenchUnit {
		expected = NativeSourceCallbackEntrenchUnit
	}
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, expected); err != nil {
		return err
	}
	a, p, index, err := nativeSourceEntrenchBinding(*trial.state, e)
	if err != nil {
		return err
	}
	if e.Kind == NativeSourceEventEntrenchOrder {
		if err = nativeSourceOrdinaryIdleFinalInputs(*trial.state, s.actor, []string{a.ID}, trial.runtime); err != nil {
			return err
		}
		// AddOrders installs UNIT_ORDER_ENTRENCH and immediately ExecuteOrders on
		// the actual selected owner. It sets Executed, then removes the completed
		// order; only its per-member AfterCurrent EntrenchUnit children remain.
		// ExecuteOrders4780 SETS this flag; it does not reject a later new
		// order merely because an earlier move already executed this round.
		// The exact source serial/OrderConsumed binding above prevents replay.
		a.NativeBegin.ExecutedThisTurn = true
		p.OrderConsumed = true
		events := make([]NativeSourceEvent, 0, len(a.UnitIDs))
		for _, id := range a.UnitIDs {
			serial := trial.state.NativeSourceTurn.Events.NextSerial + uint64(len(events))
			p.Units = append(p.Units, NativeSourceEntrenchUnit{ID: id, Serial: serial})
			events = append(events, NativeSourceEvent{Kind: NativeSourceEventEntrenchUnit, Actor: s.actor, SubjectID: id})
		}
		if err = trial.insertBatchWithClone(nativeSourceAfterCurrent, events, f.writerTurn); err != nil {
			return err
		}
	} else {
		u, known := unitByID(*trial.state, e.SubjectID)
		if !known || u.NativeMovement == nil || u.NativeMovement.ResetFlags == nil {
			return ErrNativeSourceFrameUnavailable
		}
		d, known := trial.runtime.Unit(u.TypeID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		if !u.Fortified && runtimeUnitDefinitionHasEffect(d, EffectCanEntrench) {
			if trial.state.NativeSourceTurn.FortifyTriggersEmpty == nil || !*trial.state.NativeSourceTurn.FortifyTriggersEmpty {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			u.NativeMovement.ResetFlags.Entrenching = true
		}
		p.Units[index].Consumed = true
	}
	firstWriter := trial.state.NativeSourceTurn.Scheduler
	if err = trial.finishSourceEventCandidate(trial.state.Phase.Turn, f.writerTurn, nil); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	if f != nil {
		if f.turn != nil {
			f.turn = s.state.NativeSourceTurn
		} else if seed.input != nil {
			// Verify both actual writers (insertion and consumption), not just the
			// final image. W(codec)==writer and W(writer)==writer on this scheduler.
			if seed.matchesWriter(firstWriter) {
				*f = seed.afterWriter(s.state.NativeSourceTurn)
			}
		}
	}
	return nil
}

func (read *participantValidationRead) validateNativeSourceEntrench(a Army) error {
	state, r := *read.state, read.runtime
	if a.NativeBegin == nil || a.NativeBegin.Entrench == nil {
		return nil
	}
	p := a.NativeBegin.Entrench
	ref := p.Producer
	if p.Serial == 0 || p.Units == nil || len(p.Units) > maxArmySize || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || p.Serial >= state.NativeSourceTurn.Events.NextSerial || ref.Actor != a.OwnerID || ref.EventActor != a.OwnerID || ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackMatchResources || ref.CallbackOrdinal != 1 || ref.MatchCycle < 0 {
		return ErrNativeSourceFrameUnavailable
	}
	cycles, err := nativeSourceMatchingCycles(r)
	if err != nil || ref.MatchCycle != cycles-1 {
		return ErrNativeSourceFrameUnavailable
	}
	c, err := read.cursor(a.OwnerID)
	if err != nil {
		return err
	}
	if c == nil || c.SourceRound == nil || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != r.NativeController.CatalogHash || ref.NativeIdentityHash != c.NativeIdentityHash || ref.SubjectID != "" || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < c.Genesis.Turn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *c.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > c.Invocation || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	if p.Serial <= ref.EventSerial || p.Serial == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	if p.OrderConsumed && len(p.Units) == 0 || !p.OrderConsumed && len(p.Units) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	if !p.OrderConsumed {
		pending := false
		for _, e := range state.NativeSourceTurn.Events.Queue {
			if e.Kind == NativeSourceEventEntrenchOrder && e.Serial == p.Serial && e.Actor == a.OwnerID && e.SubjectID == a.ID && e.Turn == ref.FrameTurn && e.PlayerRound == ref.PlayerRound {
				pending = true
			}
		}
		if e := state.NativeSourceTurn.Events.Current; e != nil && e.Kind == NativeSourceEventEntrenchOrder && e.Serial == p.Serial && e.Actor == a.OwnerID && e.SubjectID == a.ID && e.Turn == ref.FrameTurn && e.PlayerRound == ref.PlayerRound {
			pending = true
		}
		if !pending {
			return ErrNativeSourceFrameUnavailable
		}
	}
	seen := map[string]bool{}
	last := p.Serial
	for _, child := range p.Units {
		if !physicalBodyToken(child.ID) || seen[child.ID] || child.Serial <= last || child.Serial >= state.NativeSourceTurn.Events.NextSerial || !p.OrderConsumed {
			return ErrNativeSourceFrameUnavailable
		}
		if !child.Consumed {
			pending := false
			for _, e := range state.NativeSourceTurn.Events.Queue {
				if e.Kind == NativeSourceEventEntrenchUnit && e.Serial == child.Serial && e.Actor == a.OwnerID && e.SubjectID == child.ID && e.Turn == ref.FrameTurn && e.PlayerRound == ref.PlayerRound {
					pending = true
				}
			}
			if e := state.NativeSourceTurn.Events.Current; e != nil && e.Kind == NativeSourceEventEntrenchUnit && e.Serial == child.Serial && e.Actor == a.OwnerID && e.SubjectID == child.ID && e.Turn == ref.FrameTurn && e.PlayerRound == ref.PlayerRound {
				pending = true
			}
			if !pending {
				return ErrNativeSourceFrameUnavailable
			}
		}
		last = child.Serial
		seen[child.ID] = true
	}
	return nil
}

// A traveling singleton cannot issue an on-map order. After a facility arrival
// the finite-fuel branch continues before EntrenchOrder, even on later turns.
func sourceAircraftAtRest(s State, u Unit, r *rules.RuntimeRules) bool {
	if u.Domain != DomainAir || u.MaxFuel <= 0 || !hasEffect(u.Effects, EffectNoFuelThenCrash) {
		return false
	}
	if u.InSpace {
		return knownSourceOrbit(s, u)
	}
	if city, ok := cityByTile(s, u.TileID); ok && city.OwnerID == u.OwnerID && u.TransportID == "" {
		return true
	}
	if u.TransportID != "" || u.Fuel != u.MaxFuel {
		return false
	}
	ready, err := nativeUnitCanRefuel(s, u, r)
	return ready && err == nil
}
