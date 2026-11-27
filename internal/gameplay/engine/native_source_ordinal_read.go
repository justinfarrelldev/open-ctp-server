package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// A successful frame entry admits the post-body header before the ordinal
// writer clones Events. Only the private successor can finish that read. A
// borrowed poll, factory, new header or unrelated FIFO copy ends the scope.
type privateOrdinalWriter struct {
	before *NativeSourceEventFrontier
	turn   *NativeSourceTurnState
}

func privateTurnOrdinal(before, after *NativeSourceEventFrontier) bool {
	if before == nil || before.Current == nil || after == nil || after.Current == nil {
		return false
	}
	switch before.Current.Kind {
	case NativeSourceEventBeginTurn:
		// Neither side can supply a transient PlayerBegin invocation witness.
		if !privateBeginOrdinalPair(before.Current.Callback, after.Current.Callback) {
			return false
		}
	case NativeSourceEventEndTurn:
	default:
		return false
	}
	return callbackOrdinalOnly(before, after)
}

func privateBeginOrdinalPair(from, to NativeSourceCallbackKind) bool {
	switch from {
	case NativeSourceCallbackGovernment:
		return to == NativeSourceCallbackPublicWorks
	case NativeSourceCallbackPublicWorks:
		return to == NativeSourceCallbackScience
	case NativeSourceCallbackScience:
		return to == NativeSourceCallbackResearch
	case NativeSourceCallbackDiplomatAttributes:
		return to == NativeSourceCallbackDiplomatPiracy
	case NativeSourceCallbackDiplomatPiracy:
		return to == NativeSourceCallbackDiplomatRegard
	case NativeSourceCallbackDiplomatRegard:
		return to == NativeSourceCallbackDiplomatPreparePolicies
	case NativeSourceCallbackDiplomatPreparePolicies:
		return to == NativeSourceCallbackNextStrategic
	case NativeSourceCallbackNextStrategic:
		return to == NativeSourceCallbackNextDiplomatic
	case NativeSourceCallbackNextDiplomatic:
		return to == NativeSourceCallbackDiplomatIncursion
	case NativeSourceCallbackDiplomatIncursion:
		return to == NativeSourceCallbackDiplomatAgreements
	case NativeSourceCallbackDiplomatAgreements:
		return to == NativeSourceCallbackDiplomatWorldUnion
	}
	return false
}

// A single background dispatcher iteration. The preceding writer image is
// consumed at the first read. Capture the new frontier only at the final
// frame entry, after any participant, strategy, diplomacy or queue writes.
// Nothing here is stored on a session, passed to a factory or kept on yield.
type privateOrdinalStep struct {
	prior, written *privateOrdinalWriter
	dispatch       *closedDispatchAdmission
}

func (s *privateOrdinalStep) scope(state *State, actor string, kind NativeSourceCallbackKind) (nativeSourceCallbackScope, error) {
	if s == nil {
		return openNativeSourceCallbackScope(state, actor, kind)
	}
	if s.prior == nil {
		ref, _, err := s.dispatch.reference(*state, actor, kind)
		return nativeSourceCallbackScope{state: state, ref: ref}, err
	}
	prior := s.prior
	s.prior = nil
	if state.NativeSourcePreflight || state.NativeSourceTurn != prior.turn || !privateTurnOrdinal(prior.before, prior.turn.Events) || !schedulerFIFOWithoutProposals(*state) {
		return openNativeSourceCallbackScope(state, actor, kind)
	}
	r, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return nativeSourceCallbackScope{}, err
	}
	if err := validateFIFOOnlyCandidate(*state, r); err != nil {
		return nativeSourceCallbackScope{}, err
	}
	ref, err := callbackReferenceForValidatedTurn(*state, actor, kind, r)
	if err != nil {
		return nativeSourceCallbackScope{}, err
	}
	return nativeSourceCallbackScope{state: state, ref: ref}, nil
}

func (s *privateOrdinalStep) reference(state *State, actor string, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	scope, err := s.scope(state, actor, kind)
	return scope.ref, err
}

func (s *privateOrdinalStep) enter(state *State, kind NativeSourceCallbackKind) error {
	if s == nil {
		return enterNativeSourceCallback(state, kind)
	}
	before := state.NativeSourceTurn.Events
	if err := s.dispatch.advanceOrdinal(state, kind, s.validateOneUseOrdinal); err != nil {
		return err
	}
	s.written = &privateOrdinalWriter{before, state.NativeSourceTurn}
	return nil
}

// Begin/End bodies can change the world before entering the next ordinal. Read
// the actual live slots, but do not freeze this intermediate world: the frame
// writer immediately advances its generation and then replaces Current. The
// next iteration uses privateOrdinalWriter, not this intermediate admission.
func (s *privateOrdinalStep) validateOneUseOrdinal(state State, r *rules.RuntimeRules) error {
	a := s.dispatch
	if a == nil || a.producer != nil || !a.ownsSlotRead() {
		return a.validateChangedWorld(state, r)
	}
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeSourceTurnForClosedDispatch(true)
}
