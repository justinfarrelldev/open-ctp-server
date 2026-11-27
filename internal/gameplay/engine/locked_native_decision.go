package engine

import (
	"context"
	"reflect"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
)

// LockedNativeDecision belongs to one synchronous actor transaction. Unlike a
// reusable prefix, it accepts no replacement world or execution policy. Its
// owner transfers a private, unmodified root; no trial escapes to the driver.
type LockedNativeDecision struct {
	writer   *LockedActorWriter
	frontier *BatchStateSnapshot
	root     State
	policy   func(context.Context, State) ProjectedNativePolicy
	prefix   *NativeCommandPrefix
	intent   LockedNativeIntentChooser
	used     *atomic.Bool // shared even if the decision value was copied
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
// With a frontier, transfer its unmodified exclusive ReadOwned result: do not
// read it again (even on quiescence or failure). With nil frontier the
// original root stays with the caller. policy is the nonmutating actor chooser.
func (w *LockedActorWriter) DecideLockedNativeCommand(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy) (LockedNativePlan, error) {
	return w.decideLockedNativeCommand(ctx, owner, frontier, root, actor, sources, policy, nil)
}

// DecideLockedNativeIntent is the service-owned decision-input route. The
// separate legacy fallback remains unrestricted and receives no intent proof.
func (w *LockedActorWriter) DecideLockedNativeIntent(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, chooser LockedNativeIntentChooser, fallback func(context.Context, State) ProjectedNativePolicy) (LockedNativePlan, error) {
	return w.decideLockedNativeCommand(ctx, owner, frontier, root, actor, sources, fallback, chooser)
}

func (w *LockedActorWriter) decideLockedNativeCommand(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy, chooser LockedNativeIntentChooser) (LockedNativePlan, error) {
	if w == nil || !owner.IsLocked() || ctx != context.Background() || policy == nil || sources.hasNativePolicyFactory() || sources.VerifyAIEvidence != nil || root.NativeSourcePreflight || root.NativePhysicalOrderError != nil || root.AIObservationTrace != nil || root.Phase.Mode != "sequential" || root.NativeSourceTurn == nil || root.NativeSourceTurn.Events == nil {
		return LockedNativePlan{}, ErrNativeSourceFrameUnavailable
	}
	sources.actorWriter = w
	p := &NativeCommandPrefix{owned: true}
	var fork *lockedPlanningFork
	if frontier != nil {
		fork = frontier.planningFork(root)
		root = fork.root
	}
	route := newLockedNativeIntentRoute(root, actor, chooser, nil)
	sources.lockedNativeIntent = route
	next, cmd, err := prepareNativeParticipantSource(ctx, root, actor, lockedNativePolicyAdapter(ctx, root, policy, chooser).Sources(sources), p, fork)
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
		p.intentResumeBlocked = route != nil && route.escaped
	} else {
		p = nil
	}
	return LockedNativePlan{Command: cmd, Decision: &LockedNativeDecision{frontier: frontier, root: root, policy: policy, prefix: p, writer: w, intent: chooser, used: new(atomic.Bool)}}, nil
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

// PreCommandRoot lends the original (not the normalized planning trial) to
// the locked gateway for read-only authorization and visibility. Planning
// validated precisely this raw image. Never mutate its backing storage;
// visibility produces a replacement Fog slice.
func (d *LockedNativeDecision) PreCommandRoot(owner actorbatch.Owner) (State, error) {
	if !owner.IsLocked() || d == nil || d.policy == nil || d.used != nil && d.used.Load() {
		return State{}, ErrNativeSourceFrameUnavailable
	}
	return d.root, nil
}

// ApplyLocked is the service-owned continuation. Between the decision and the
// execution clone, the gateway installs only its read-only SQL evidence verifier.
// A verifier already configured in Sources is unrestricted; discard the planned
// trial and validate again after its call.
func (d *LockedNativeDecision) ApplyLocked(ctx context.Context, owner actorbatch.Owner, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, verifyLockedEvidence func(AIEvidenceRequest) error) (State, []Event, Result, error) {
	return d.applyLocked(ctx, owner, fog, cmd, pin, sources, verifyLockedEvidence, nil)
}

func (d *LockedNativeDecision) applyLocked(ctx context.Context, owner actorbatch.Owner, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, verifyLockedEvidence func(AIEvidenceRequest) error, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	if !owner.IsLocked() || !d.take() {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if sources.VerifyAIEvidence != nil {
		// A configured hook can replace even valid inputs before the copy.
		// Its continuation cannot resume the earlier planning trial either.
		d.prefix, d.writer, d.intent = nil, nil, nil
		return d.apply(ctx, actorbatch.Owner{}, fog, cmd, pin, sources, nil)
	}
	sources.VerifyAIEvidence = verifyLockedEvidence
	return d.apply(ctx, owner, fog, cmd, pin, sources, observation)
}

// Apply consumes the decision even on rejection. The gateway's pre-command
// sight upgrade is the only writer between decide and submit. Changed fog,
// including legacy nil/empty shapes, invalidates the prepared dispatcher.
func (d *LockedNativeDecision) Apply(ctx context.Context, fog []FogObservation, cmd Command, pin RulesPin, sources Sources) (State, []Event, Result, error) {
	if !d.take() {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	return d.apply(ctx, actorbatch.Owner{}, fog, cmd, pin, sources, nil)
}

func (d *LockedNativeDecision) take() bool {
	return d != nil && d.policy != nil && (d.used == nil || !d.used.Swap(true))
}

func (d *LockedNativeDecision) apply(ctx context.Context, owner actorbatch.Owner, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	root, policy, p, writer, intent := d.root, d.policy, d.prefix, d.writer, d.intent
	*d = LockedNativeDecision{}
	if policy == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sameFog := sameActorStorage(reflect.ValueOf(root.Fog), reflect.ValueOf(fog))
	if !sameFog || intent != nil && (!owner.IsLocked() || ctx != context.Background()) {
		p = nil
	}
	root.Fog = fog
	if sources.hasNativePolicyFactory() {
		return ApplyContext(ctx, root, cmd, pin, sources)
	}
	if ctx == context.Background() {
		sources.actorWriter = writer
	}
	chooser := lockedNativePolicyAdapter(ctx, root, policy, intent)
	if p != nil {
		chooser = p.checkedOfferOrPolicy(chooser)
	}
	if owner.IsLocked() && ctx == context.Background() && chooser != nil {
		if sameFog {
			sources.lockedNativeIntent = newLockedNativeIntentRoute(root, cmd.ActorPlayerID, intent, p)
		}
		admission := unchangedLockedRoot
		if !sameFog {
			admission = changedLockedRoot
		}
		if writer == nil {
			observation = nil
		}
		return applyContextWithPrefix(ctx, root, cmd, pin, chooser.Sources(sources), p, admission, observation)
	}
	return ApplyProjectedNativeCommand(ctx, root, cmd, pin, sources, p, chooser)
}

// Do not lend the original root to the fallback adapter until an unsupported
// request actually takes that route. The detached chooser never needs it.
func lockedNativePolicyAdapter(ctx context.Context, root State, fallback func(context.Context, State) ProjectedNativePolicy, intent LockedNativeIntentChooser) ProjectedNativePolicy {
	if intent == nil {
		return fallback(ctx, root)
	}
	var legacy ProjectedNativePolicy
	return func(actual State, request NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		if legacy == nil {
			legacy = fallback(ctx, root)
			if legacy == nil {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		return legacy(actual, request)
	}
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
