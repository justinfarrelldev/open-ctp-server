package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Lives only inside the EndTurn trial, from GetNewArmy to CreatedArmy POST.
// A saved queue event, unit ID prefix, or current roster cannot supply it.
type nativeAnnualBarbarianArmyBirth struct {
	actor, unitID, armyID string
	turn                  int
	round                 int32
}

func nativeSourceAnnualBarbarianCtorBound(state *State, u *Unit, s *nativeSourceResolutionSession) bool {
	if s == nil || s.state != state || !s.processing || (s.purpose != nativeParticipantExecute && s.purpose != nativeParticipantReadPlan) || s.checkRoots() != nil || u == nil ||
		s.annualBarbarianCtorID != u.ID || u.ID == "" || u.OwnerID != s.actor || u.ArmyID != "" ||
		!physicalOnMap(*u) || u.Domain != DomainLand || !isBarbarianPlayer(*state, s.actor) {
		return false
	}
	frontier := state.NativeSourceTurn.Events
	e := frontier.Current
	return frontier.Pause == "" && frontier.SelectedActor == s.actor && e != nil && e.Kind == NativeSourceEventEndTurn && e.Callback == NativeSourceCallbackStartNewYear && e.Actor != s.actor
}

func (s *nativeSourceResolutionSession) appendNativeAnnualBarbarian(id, seed string) error {
	s.annualBarbarianCtorID = id
	defer func() { s.annualBarbarianCtorID = "" }()
	u, known := unitByID(*s.state, id)
	if !known || !nativeSourceAnnualBarbarianCtorBound(s.state, u, s) ||
		s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.runtime.NativeArmyRosterVersion != rules.NativeArmyRosterVersion ||
		!nativeSourcePlayerScriptsExclude(s.runtime, "CreatedArmy") || !nativeSourcePlayerScriptsExclude(s.runtime, "AddUnitToArmy") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound < 1 {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativePhysicalUnitAppendedWithExecution(s.state, id, s, seed); err != nil {
		return err
	}
	army, known := armyByID(s.state, u.ArmyID)
	if !known || !nativeSingletonMember(*u, army) || army.NativeBegin == nil || army.NativeOrders != nil {
		return ErrNativeSourceFrameUnavailable
	}
	army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
	// InsertUnitReference's AddUnitToArmy runs AfterCurrent, before the
	// GetNewArmy Tail callback. The shared append has already joined the sole
	// member; POST must see that same actual singleton, not an empty proxy.
	serial := s.state.NativeSourceTurn.Events.NextSerial
	if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventCreatedArmy, Actor: s.actor, SubjectID: army.ID}); err != nil {
		return err
	}
	trace := s.state.AIObservationTrace // The actual singleton mint owns this trace.
	if trace == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if trace.annualBarbarianBirths == nil {
		trace.annualBarbarianBirths = make(map[uint64]nativeAnnualBarbarianArmyBirth)
	}
	trace.annualBarbarianBirths[serial] = nativeAnnualBarbarianArmyBirth{actor: s.actor, unitID: u.ID, armyID: army.ID, turn: s.state.Phase.Turn, round: *cursor.SourceRound}
	return nil
}

func nativeAnnualBarbarianCreatedArmy(state State, e NativeSourceEvent) bool {
	trace := state.AIObservationTrace
	if e.Kind != NativeSourceEventCreatedArmy || trace == nil || state.NativeSourcePreflight {
		return false
	}
	birth, known := trace.annualBarbarianBirths[e.Serial]
	if !known || birth.actor != e.Actor || birth.armyID != e.SubjectID || birth.turn != e.Turn || birth.round != e.PlayerRound {
		return false
	}
	u, known := unitByID(state, birth.unitID)
	army, armyKnown := armyByID(&state, e.SubjectID)
	return known && armyKnown && u.OwnerID == e.Actor && nativeSingletonMember(*u, army) && physicalOnMap(*u) && u.NativeVision != nil
}

// EndTurn normally publishes the next pending Begin. Drain the annual births
// first, without publishing their transient ownership or jumping older tails.
func (s *nativeSourceResolutionSession) drainNativeAnnualBarbarianArmies() error {
	for s.state.AIObservationTrace != nil && len(s.state.AIObservationTrace.annualBarbarianBirths) != 0 {
		queue := s.state.NativeSourceTurn.Events.Queue
		if len(queue) == 0 || (queue[0].Kind != NativeSourceEventBuyFront && !nativeAnnualBarbarianCreatedArmy(*s.state, queue[0])) {
			return ErrNativeSourceFrameUnavailable
		}
		if err := beginNativeSourceEvent(s.state); err != nil {
			return err
		}
		if queue[0].Kind == NativeSourceEventBuyFront {
			if err := s.runBuyFrontEvent(); err != nil {
				return err
			}
		} else if err := s.runNativeSourceCreatedArmy(); err != nil {
			return err
		}
	}
	return nil
}
