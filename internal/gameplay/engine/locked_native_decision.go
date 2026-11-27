package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
)

// LockedNativeDecision belongs to one synchronous actor transaction. Unlike a
// reusable prefix, it accepts no replacement world or execution policy. Its
// owner transfers a private, unmodified root; no trial escapes to the driver.
type LockedNativeDecision struct {
	writer *LockedActorWriter
	root   State
	policy func(context.Context, State) ProjectedNativePolicy
	prefix *NativeCommandPrefix
}

// LockedNativePlan contains either an ordinary order with its execution root,
// or a detached, quiescent trial for projection only. A quiescent trial cannot
// authorize command execution and must never replace the submission root.
type LockedNativePlan struct {
	Command   *Command
	Decision  *LockedNativeDecision
	Quiescent *State
}

// DecideLockedNativeCommand is the built-in gateway's private-root protocol.
// policy must be its actor-projected, nonmutating chooser, not a Sources hook.
func (w *LockedActorWriter) DecideLockedNativeCommand(ctx context.Context, owner actorbatch.Owner, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy) (LockedNativePlan, error) {
	if w == nil || !owner.IsLocked() || ctx != context.Background() || policy == nil || sources.hasNativePolicyFactory() || sources.VerifyAIEvidence != nil || root.NativeSourcePreflight || root.NativePhysicalOrderError != nil || root.AIObservationTrace != nil || root.Phase.Mode != "sequential" || root.NativeSourceTurn == nil || root.NativeSourceTurn.Events == nil {
		return LockedNativePlan{}, ErrNativeSourceFrameUnavailable
	}
	sources.actorWriter = w
	p := &NativeCommandPrefix{owned: true}
	next, cmd, err := prepareNativeParticipantSource(ctx, root, actor, policy(ctx, root).Sources(sources), p)
	if err != nil {
		return LockedNativePlan{}, err
	}
	if cmd == nil {
		return LockedNativePlan{Quiescent: &next}, nil
	}
	// The matching transfer was marked by the dispatcher before its chooser.
	if p.positiveMatchingPolicy || sameDecisionEvent(root, next, cmd.Type) {
		p.after = &next
		p.expected = cloneNativeProgressCommand(*cmd)
	} else {
		p = nil
	}
	return LockedNativePlan{Command: cmd, Decision: &LockedNativeDecision{root: root, policy: policy, prefix: p, writer: w}}, nil
}

// No change of FIFO event or command-sensitive BeginSales drain is allowed.
func sameDecisionEvent(root, trial State, body string) bool {
	events := root.NativeSourceTurn.Events
	head := events.Current
	if head == nil && len(events.Queue) > 0 {
		head = &events.Queue[0]
	}
	at := trial.NativeSourceTurn.Events.Current
	if head == nil || at == nil || head.Serial != at.Serial || head.Kind != at.Kind {
		return false
	}
	switch at.Callback {
	case NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch:
		return at.Kind == NativeSourceEventBeginTurn && body == CommandSetSocialPolicy
	case NativeSourceCallbackPlayerEnd:
		return at.Kind == NativeSourceEventEndTurn && body == CommandPass
	}
	return false
}

// Apply consumes the decision even on rejection. The gateway's pre-command
// sight upgrade is the only writer between decide and submit. Changed fog,
// including legacy nil/empty shapes, invalidates the prepared dispatcher.
func (d *LockedNativeDecision) Apply(ctx context.Context, fog []FogObservation, cmd Command, pin RulesPin, sources Sources) (State, []Event, Result, error) {
	root, policy, p, writer := d.root, d.policy, d.prefix, d.writer
	*d = LockedNativeDecision{}
	if policy == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if p != nil && !reflect.DeepEqual(root.Fog, fog) {
		p = nil
	}
	root.Fog = fog
	if sources.hasNativePolicyFactory() {
		return ApplyContext(ctx, root, cmd, pin, sources)
	}
	if ctx == context.Background() {
		sources.actorWriter = writer
	}
	chooser := policy(ctx, root)
	if p != nil {
		chooser = p.checkedOfferOrPolicy(chooser)
	}
	return ApplyProjectedNativeCommand(ctx, root, cmd, pin, sources, p, chooser)
}

// Only a successful command-bound transfer consumes after. At the very next
// factory, bind the independently proposed data to its fresh EXECUTE origin.
// afterFactory, callback work admission and the physical handler still check it.
func (p *NativeCommandPrefix) checkedOfferOrPolicy(cold ProjectedNativePolicy) ProjectedNativePolicy {
	return func(actual State, request NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		if p.after == nil && p.offerScope != nil {
			planned := p.offerScope
			p.offerScope = nil
			scope := request
			scope.origin, scope.ProposedWork, scope.Command = nil, nil, Command{}
			if request.origin != nil && request.origin.purpose == nativeParticipantExecute && reflect.DeepEqual(*planned, scope) && reflect.DeepEqual(p.expected, request.Command) {
				cmd := p.expected
				return NewNativePolicyDecision(request, NativeParticipantPolicyProposeBody, &NativeParticipantPolicyBody{Type: cmd.Type, CommandID: cmd.ID, Payload: cmd.Payload, Work: cmd.AI})
			}
		}
		return cold(actual, request)
	}
}
