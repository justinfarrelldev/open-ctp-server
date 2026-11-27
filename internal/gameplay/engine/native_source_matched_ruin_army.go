package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Transient ownership from the accepted MoveUnits body to CreatedArmy POST.
// A queued event, saved move, or current roster cannot recreate it.
type nativeMatchedRuinArmyBirth struct {
	move           NativeSourceCallbackReference
	unitID, armyID string
	serial         uint64
}

func (b nativeMatchedRuinArmyBirth) matches(e NativeSourceEvent) bool {
	return b.move.EventKind == NativeSourceEventMoveUnits && b.move.Callback == NativeSourceCallbackMoveUnits &&
		b.unitID != "" && b.armyID != "" && b.armyID != b.move.SubjectID && b.serial > b.move.EventSerial &&
		e.Kind == NativeSourceEventCreatedArmy && e.Serial == b.serial && e.Actor == b.move.Actor && e.SubjectID == b.armyID &&
		e.Turn == b.move.FrameTurn && e.PlayerRound == b.move.PlayerRound
}

func nativeSourceMatchedRuinCtorBound(state *State, unit *Unit, s *nativeSourceResolutionSession) bool {
	if state == nil || unit == nil || s == nil || s.state != state || !s.processing || s.purpose != nativeParticipantExecute || s.checkRoots() != nil ||
		s.matchedMove == nil || s.command == nil || s.command.Type != CommandMoveUnit || s.ruinCtorID != unit.ID || unit.ID == "" || unit.OwnerID != s.actor || !physicalOnMap(*unit) || unit.Domain != DomainLand || unit.TileID != s.matchedMove.toTileID {
		return false
	}
	frontier := state.NativeSourceTurn.Events
	e := frontier.Current
	return frontier.Pause == "" && frontier.SelectedActor == s.actor && e != nil && e.Kind == NativeSourceEventMoveUnits && e.Callback == NativeSourceCallbackMoveUnits && s.ruinMove.EventSerial == e.Serial && s.ruinMove.FrameGeneration == e.CallbackFrameGeneration && s.nativeSourceMoveEventInputs(*e) == nil
}

func (s *nativeSourceResolutionSession) appendNativeMatchedRuinArmy(id string) error {
	s.ruinCtorID = id
	defer func() { s.ruinCtorID = "" }()
	u, known := unitByID(*s.state, id)
	if !known || !nativeSourceMatchedRuinCtorBound(s.state, u, s) || u.ArmyID != "" ||
		s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.runtime.NativeArmyRosterVersion != rules.NativeArmyRosterVersion ||
		!nativeSourcePlayerScriptsExclude(s.runtime, "CreatedArmy") || !nativeSourcePlayerScriptsExclude(s.runtime, "AddUnitToArmy") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := nativePhysicalUnitAppendedWithExecution(s.state, id, s, id); err != nil {
		return err
	}
	army, known := armyByID(s.state, u.ArmyID)
	if !known || !nativeSingletonMember(*u, army) || u.NativeVision == nil || army.NativeBegin == nil || army.NativeOrders != nil {
		return ErrNativeSourceFrameUnavailable
	}
	army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
	// GoodyHut::OpenGoody -> Player::InsertUnitReference/GetNewArmy. The
	// checked singleton append joins AddUnitToArmy (AFTER_CURRENT); CreatedArmy
	// still goes globally at TAIL, behind the already enqueued ProcessMatches.
	serial := s.state.NativeSourceTurn.Events.NextSerial
	if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventCreatedArmy, Actor: s.actor, SubjectID: army.ID}); err != nil {
		return err
	}
	trace := s.state.AIObservationTrace
	if trace == nil || trace.matchedRuinArmy != nil {
		return ErrNativeSourceFrameUnavailable
	}
	trace.matchedRuinArmy = &nativeMatchedRuinArmyBirth{move: s.ruinMove, unitID: u.ID, armyID: army.ID, serial: serial}
	return nil
}

func nativeSourceMatchedRuinCreatedArmy(state State, e NativeSourceEvent) *nativeMatchedRuinArmyBirth {
	trace := state.AIObservationTrace
	if state.NativeSourcePreflight || trace == nil || trace.matchedRuinArmy == nil || !trace.matchedRuinArmy.matches(e) {
		return nil
	}
	b := trace.matchedRuinArmy
	move, err := nativeSourceMoveRecord(&state, e.Actor)
	if err != nil || len(move.Steps) < 3 || move.Steps[2] != b.move {
		return nil
	}
	u, known := unitByID(state, b.unitID)
	army, armyKnown := armyByID(&state, b.armyID)
	if !known || !armyKnown || u.OwnerID != e.Actor || u.TileID != move.ToTileID || u.NativeVision == nil || !nativeSingletonMember(*u, army) {
		return nil
	}
	return b
}

// The first ProcessMatches was enqueued before MoveUnits. The live army is
// physically present, but it does not belong to any scheduler list until its
// own CreatedArmy POST. Do not classify it from the roster at this earlier event.
func nativeSourceMatchArmyRoster(state State, actor string, armies []string) []string {
	trace := state.AIObservationTrace
	if trace == nil || trace.matchedRuinArmy == nil || trace.matchedRuinArmy.move.Actor != actor {
		return armies
	}
	b := trace.matchedRuinArmy
	for _, e := range state.NativeSourceTurn.Events.Queue {
		if nativeSourceMatchedRuinCreatedArmy(state, e) != nil {
			return nativeSourceWithoutArmy(armies, b.armyID)
		}
	}
	return armies
}

func nativeSourceRuinSquadBirthHasMove(work *NativeSourceSchedulerWork, birth NativeSourceSquadBirth) bool {
	if birth.RuinMove == nil {
		return true
	}
	valid := func(p *NativeSourceMatchingPass) bool {
		return p != nil && p.Move != nil && p.Move.Complete && len(p.Move.Steps) == 4 && p.Move.Steps[2] == *birth.RuinMove
	}
	if valid(work.Matching) {
		return true
	}
	for _, record := range work.MatchingHistory {
		p := record.borrow()
		if valid(p) {
			return true
		}
	}
	return false
}

// World::InsertUnit invokes DoVision before Player::InsertUnitReference.
// This branch enters no foreign sight/contact/wake handler: the pinned vision
// maximum, including the Earth pole rule, excludes every possible foreign pair.
func (s *nativeSourceResolutionSession) runNativeMatchedRuinVision(u *Unit) error {
	state, r := s.state, s.runtime
	catalog := r.NativeUnitVision
	if !nativeSourceMatchedRuinCtorBound(state, u, s) || catalog == nil || rules.ValidateNativeUnitVision(catalog) != nil || u.NativeVision != nil || !nativeSourceFundedUnitVisionClosed(*state, u.OwnerID, u.TileID, r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p, known := playerByIDValue(*state, u.OwnerID)
	v, pinned := catalog.Unit(u.TypeID)
	d, defined := r.Unit(u.TypeID)
	if !known || p.NativeIndex == nil || *p.NativeIndex <= 0 || *p.NativeIndex >= rules.OriginalMaxPlayers || !pinned || v.CityOrTrader || !defined ||
		d.NativeBegin == nil || d.NativeBegin.SourceSHA256 != catalog.SourceSHA256 || d.NativeBegin.SourceIndex != v.SourceIndex {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	bit := uint32(1) << uint(*p.NativeIndex)
	u.NativeVision = &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: bit, Temporary: bit, Ever: 1 | bit, Radar: bit}
	return nil
}
