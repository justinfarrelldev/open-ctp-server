package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeCommandPrefix holds detached engine data, never a policy or work
// admission. Only the outer batch prepare/apply pair sees it. Nested source
// sessions, post-body drains and mechanical probes cannot resume it.
type NativeCommandPrefix struct {
	owned                  bool // minted only inside LockedNativeDecision; never exported as a hint
	offerScope             *NativeParticipantProgressRequest
	before                 State
	wireBefore             guardedWorld
	after                  *State
	runtime                *rules.RuntimeRules
	expected               Command
	nextFIFOAdmitted       bool
	positiveMatchingPolicy bool
}

// PrepareBatchNativeParticipantSource optionally retains the consecutive
// source-owned handlers before the first possible authority-dependent call.
func PrepareBatchNativeParticipantSource(ctx context.Context, state State, actor string, sources Sources) (State, *NativeCommandPrefix, error) {
	p := new(NativeCommandPrefix)
	next, cmd, err := prepareNativeParticipantSource(ctx, state, actor, sources, p, nil)
	if err != nil || cmd == nil || cmd.ActorPlayerID != actor || p.after == nil {
		return next, nil, err
	}
	p.expected = cloneNativeProgressCommand(*cmd)
	return next, p, nil
}

// The FIFO entry and private part of these handlers read only the pinned
// world and rules (including its RetailRNG). The dispatcher separately ends
// recording at the negotiation route and matching decision, before a callout.
// Stop before unknown event entry, not just its eventual callback.
func nativeCommandPrefixStep(s State) bool {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil {
		return false
	}
	f := s.NativeSourceTurn.Events
	if f.Current != nil {
		return f.Current.Kind == NativeSourceEventBeginTurn && (f.Current.Callback == NativeSourceCallbackPlayerBegin || f.Current.Callback == NativeSourceCallbackPlayerStrengths)
	}
	if len(f.Queue) == 0 {
		// Only the scheduler dispatch, never a deferred EndTurn body.
		d := s.NativeSourceTurn.Director
		return s.NativeSourceTurn.Stage == NativeSourceStageDispatch && d != nil && d.End == nil && d.Held == nil && len(d.Queue) != 0
	}
	switch f.Queue[0].Kind {
	case NativeSourceEventBeginTurn,
		NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience, NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn,
		NativeSourceEventBeginAllCities, NativeSourceEventCityPreProduction, NativeSourceEventBeginProduction, NativeSourceEventCityBegin, NativeSourceEventBuildFront,
		NativeSourceEventBeginSupport, NativeSourceEventBeginImprovements, NativeSourceEventUnitVision, NativeSourceEventCityVision,
		NativeSourceEventBeginAgreements, NativeSourceEventResetMovement, NativeSourceEventAttemptRevolt, NativeSourceEventBeginEndGame,
		NativeSourceEventBeginUnit, NativeSourceEventBeginArmy, NativeSourceEventBeginGovernment,
		NativeSourceEventFinishBegin, NativeSourceEventComputeMotivations, NativeSourceEventFinishBuildPhase,
		NativeSourceEventStartNegotiations, NativeSourceEventStartMovePhase, NativeSourceEventAIFinishBegin,
		NativeSourceEventBeginScheduler:
		return true
	}
	return false
}

func (p *NativeCommandPrefix) captureInput(s State, r *rules.RuntimeRules) bool {
	// The typed baseline distinguishes nil/empty and all non-wire fields. The
	// wire guard distinguishes signed zeros; both include the complete fog.
	before, err := copyOwnedStateFields(s)
	if err != nil || s.NativeSourcePreflight || s.NativePhysicalOrderError != nil || s.AIObservationTrace != nil || !reflect.DeepEqual(s, before) {
		return false
	}
	guard, err := captureGuardedWorld(s, r)
	if err != nil {
		return false
	}
	p.before, p.runtime, p.wireBefore = before, r, guard
	return true
}

// Optional copies must not introduce errors or normalize a writer's state.
func exactPrefixCopy(s State) *State {
	if s.NativeSourcePreflight || s.AIObservationTrace != nil || s.NativePhysicalOrderError != nil {
		return nil
	}
	owned, err := copyOwnedStateFields(s)
	if err != nil || !reflect.DeepEqual(owned, s) {
		return nil
	}
	// Go numeric equality treats +0 and -0 as equal. The closed wire image
	// also binds their signs without treating a digest as authority.
	guard, err := captureGuardedWorld(s, nil)
	if err != nil {
		return nil
	}
	if same, err := guard.matches(owned, nil); err != nil || !same {
		return nil
	}
	return &owned
}

func (p *NativeCommandPrefix) resume(ctx context.Context, actual *State, cmd *Command, r *rules.RuntimeRules) bool {
	if p != nil && p.owned {
		if ctx != context.Background() || p.after == nil || cmd == nil || !reflect.DeepEqual(p.expected, *cmd) || !rules.EqualRuntimeRules(p.runtime, r) {
			return false
		}
		*actual = *p.after
		p.after = nil
		return true
	}
	if p == nil || p.after == nil || ctx != context.Background() || cmd == nil || !reflect.DeepEqual(p.expected, *cmd) || !rules.EqualRuntimeRules(p.runtime, r) || !reflect.DeepEqual(p.before, *actual) {
		return false
	}
	if same, err := p.wireBefore.matches(*actual, r); err != nil || !same {
		return false
	}
	// The opaque handle may be retained by its caller. Never lend it a writable
	// alias to the execution graph, even through repeated Apply calls.
	// Sealing already proved this immutable graph survives this codec exactly.
	next, err := copyOwnedStateFields(*p.after)
	if err != nil {
		return false
	}
	*actual = next
	return true
}
