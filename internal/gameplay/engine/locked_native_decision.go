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
	gateway          *lockedGatewayRoot
	mapIntent        lockedMapIntent
	executionEscaped bool // retained on the consumed decision for its synchronous publication
	writer           *LockedActorWriter
	frontier         *BatchStateSnapshot
	root             State
	policy           func(context.Context, State) ProjectedNativePolicy
	boundPolicy      LockedNativePolicyAdapter
	actor            string
	prefix           *NativeCommandPrefix
	intent           LockedNativeIntentChooser
	used             *atomic.Bool // shared even if the decision value was copied
}

// LockedNativePlan contains either an ordinary order with its execution root,
// or a detached, quiescent trial for projection only. A quiescent trial cannot
// authorize command execution and must never replace the submission root.
type LockedNativePlan struct {
	Command   *Command
	Decision  *LockedNativeDecision
	Quiescent *State
}

// DecideLockedNativeCommand is the legacy State-taking constructor protocol.
// With a frontier, transfer its unmodified exclusive ReadOwned result: do not
// read it again (even on quiescence or failure). With nil frontier the
// original root stays with the caller. The compatibility constructor receives
// that raw root; its mutations are visible to submission, never to a snapshot.
func (w *LockedActorWriter) DecideLockedNativeCommand(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy) (LockedNativePlan, error) {
	return w.decideLockedNativeCommand(ctx, owner, frontier, root, actor, sources, policy, nil, nil)
}

// DecideLockedNativeIntent is the service-owned decision-input route. The
// separate legacy fallback remains unrestricted and receives no intent proof.
func (w *LockedActorWriter) DecideLockedNativeIntent(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, chooser LockedNativeIntentChooser, fallback func(context.Context, State) ProjectedNativePolicy) (LockedNativePlan, error) {
	return w.decideLockedNativeCommand(ctx, owner, frontier, root, actor, sources, fallback, nil, chooser)
}

// LockedNativePolicyBinding captures only the authoritative original identity
// and old work. The legacy per-callback projection may still take State; its
// constructor never needs the original world's graph.
type LockedNativePolicyBinding struct {
	Actor, Version, RulesHash, ControllerRulesHash, CatalogHash string
	GameID, Revision, Sequence                                  int64
	Turn                                                        int
	OldWork                                                     *AIPlayerWork
}

type LockedNativePolicyAdapter func(context.Context, LockedNativePolicyBinding) ProjectedNativePolicy

func (w *LockedActorWriter) DecideLockedNativeIntentWithBinding(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, chooser LockedNativeIntentChooser, fallback LockedNativePolicyAdapter) (LockedNativePlan, error) {
	return w.decideLockedNativeCommand(ctx, owner, frontier, root, actor, sources, nil, fallback, chooser)
}

func (w *LockedActorWriter) decideLockedNativeCommand(ctx context.Context, owner actorbatch.Owner, frontier *BatchStateSnapshot, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy, boundPolicy LockedNativePolicyAdapter, chooser LockedNativeIntentChooser) (LockedNativePlan, error) {
	if w == nil || !owner.IsLocked() || ctx != context.Background() || (policy == nil && boundPolicy == nil) || sources.hasNativePolicyFactory() || sources.VerifyAIEvidence != nil || root.NativeSourcePreflight || root.NativePhysicalOrderError != nil || root.AIObservationTrace != nil || root.Phase.Mode != "sequential" || root.NativeSourceTurn == nil || root.NativeSourceTurn.Events == nil {
		return LockedNativePlan{}, ErrNativeSourceFrameUnavailable
	}
	if policy != nil {
		return decideCompatibilityNativeCommand(ctx, root, actor, sources, policy, chooser)
	}
	sources.actorWriter = w
	p := &NativeCommandPrefix{owned: true}
	var fork *lockedPlanningFork
	if frontier != nil {
		fork = frontier.planningFork(root)
		root = fork.root
	}
	route := newLockedNativeIntentRoute(root, actor, chooser, nil)
	route.mapIntent = sources.mapIntent
	sources.lockedNativeIntent = route
	next, cmd, err := prepareNativeParticipantSource(ctx, root, actor, boundNativePolicy(ctx, root, actor, boundPolicy).Sources(sources), p, fork)
	if err != nil {
		return LockedNativePlan{}, err
	}
	if route.escaped {
		// The actual factory argument is the detached writer, never fork.root
		// or a stored codec baseline. Let its writes affect the cold plan,
		// but it may retain those aliases; no execution can import it.
		p, chooser, w = nil, nil, nil
	}
	if cmd == nil {
		return lockedQuiescentPlan(next, route.escaped)
	}
	// The matching transfer was marked by the dispatcher before its chooser.
	if p != nil && (p.positiveMatchingPolicy || sameDecisionEvent(root, next, cmd.Type)) {
		p.after = &next
		p.expected = cloneNativeProgressCommand(*cmd)
	} else {
		p = nil
	}
	var gateway *lockedGatewayRoot
	if fork != nil && gatewayFogSupported && len(fork.delta) == 0 && p.directGatewayOffer() {
		gateway = new(lockedGatewayRoot)
	} else if fork != nil {
		// fork.root can borrow entire records from the immutable frontier. The
		// execution protocol (including legacy progress) can lend its raw root
		// as well as its trial. Neither may carry those predecessor aliases.
		root, err = fork.executionRoot(frontier)
		if err != nil {
			return LockedNativePlan{}, err
		}
	}
	return LockedNativePlan{Command: cmd, Decision: &LockedNativeDecision{gateway: gateway, frontier: frontier, root: root, actor: actor, mapIntent: route.mapIntent, boundPolicy: boundPolicy, prefix: p, writer: w, intent: chooser, used: new(atomic.Bool)}}, nil
}

func decideCompatibilityNativeCommand(ctx context.Context, root State, actor string, sources Sources, policy func(context.Context, State) ProjectedNativePolicy, chooser LockedNativeIntentChooser) (LockedNativePlan, error) {
	// An unrestricted constructor can inspect or retain any alias in the raw
	// root. Never replace it with snapshot storage or share its trial.
	route := newLockedNativeIntentRoute(root, actor, chooser, nil)
	sources.lockedNativeIntent = route
	// Preserve the legacy eager constructor when no intent chooser was supplied.
	// With a chooser, construct only at an actual fallback, on either leg.
	if chooser != nil {
		constructor := policy
		policy = func(ctx context.Context, raw State) ProjectedNativePolicy {
			return lazyNativePolicy(func() ProjectedNativePolicy { return constructor(ctx, raw) })
		}
	}
	projected := policy(ctx, root)
	if projected != nil {
		sources = projected.Sources(sources)
	}
	next, cmd, err := PrepareNativeParticipantSource(ctx, root, actor, sources)
	if err != nil {
		return LockedNativePlan{}, err
	}
	if cmd == nil {
		return lockedQuiescentPlan(next, route.escaped)
	}
	if route.escaped {
		chooser = nil
	}
	return LockedNativePlan{Command: cmd, Decision: &LockedNativeDecision{root: root, policy: policy, intent: chooser, actor: actor, used: new(atomic.Bool)}}, nil
}

func lockedQuiescentPlan(next State, escaped bool) (LockedNativePlan, error) {
	if escaped {
		// Only the durable projection leaves planning, not the factory's writer.
		detached, err := copyOwnedStateFields(next)
		if err != nil {
			return LockedNativePlan{}, err
		}
		next = detached
	}
	return LockedNativePlan{Quiescent: &next}, nil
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

// PreCommandRoot materializes the exclusive original for the compatibility
// gateway. It never lends fixed fields from the immutable frontier. Visibility
// reads this unnormalized image and returns a replacement Fog slice.
func (d *LockedNativeDecision) PreCommandRoot(owner actorbatch.Owner) (State, error) {
	if !owner.IsLocked() || d == nil || (d.policy == nil && d.boundPolicy == nil) || d.used != nil && d.used.Load() {
		return State{}, ErrNativeSourceFrameUnavailable
	}
	if err := d.materializeGatewayRoot(); err != nil {
		return State{}, err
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
	if d.exactGatewayExecution(ctx, owner, cmd, sources, verifyLockedEvidence) && sameActorStorage(reflect.ValueOf(d.root.Fog), reflect.ValueOf(fog)) {
		// Keep a cold original available until directExecution checks the compiled
		// runtime after admission. Never attach the original to a factory request.
		d.prefix.gatewayFallback = d.frontier
	} else {
		if err := d.materializeGatewayRoot(); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if e := sources.gatewayEvidence; e != nil {
		verifyLockedEvidence = e.verify
		sources.gatewayEvidence = nil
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
	if err := d.materializeGatewayRoot(); err != nil {
		return State{}, nil, Result{}, err
	}
	return d.apply(ctx, actorbatch.Owner{}, fog, cmd, pin, sources, nil)
}

func (d *LockedNativeDecision) take() bool {
	return d != nil && (d.policy != nil || d.boundPolicy != nil) && (d.used == nil || !d.used.Swap(true))
}

func (d *LockedNativeDecision) apply(ctx context.Context, owner actorbatch.Owner, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	mapIntent := d.mapIntent
	root, policy, boundPolicy, actor, p, writer, intent := d.root, d.policy, d.boundPolicy, d.actor, d.prefix, d.writer, d.intent
	*d = LockedNativeDecision{}
	if policy == nil && boundPolicy == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sameFog := p != nil && p.gatewayFallback != nil || sameActorStorage(reflect.ValueOf(root.Fog), reflect.ValueOf(fog))
	if !sameFog || intent != nil && (!owner.IsLocked() || ctx != context.Background()) {
		p = nil
	}
	root.Fog = fog
	if sources.hasNativePolicyFactory() {
		return ApplyContext(ctx, root, cmd, pin, sources)
	}
	if policy != nil {
		if !sameFog || !owner.IsLocked() || ctx != context.Background() {
			intent = nil
		}
		sources.lockedNativeIntent = newLockedNativeIntentRoute(root, actor, intent, nil)
		return ApplyProjectedNativeCommand(ctx, root, cmd, pin, sources, nil, policy(ctx, root))
	}
	if ctx == context.Background() {
		sources.actorWriter = writer
	}
	chooser := boundNativePolicy(ctx, root, actor, func(ctx context.Context, binding LockedNativePolicyBinding) ProjectedNativePolicy {
		// This adapter is lazy: constructing the unrestricted policy marks an
		// actual execution fallback, not merely a discarded planning offer.
		d.executionEscaped = true
		return boundPolicy(ctx, binding)
	})
	if p != nil {
		chooser = p.checkedOfferOrPolicy(chooser)
	}
	if !sameFog || !owner.IsLocked() || ctx != context.Background() {
		intent = nil
	}
	sources.lockedNativeIntent = newLockedNativeIntentRoute(root, cmd.ActorPlayerID, intent, p)
	sources.lockedNativeIntent.mapIntent = mapIntent
	if owner.IsLocked() && ctx == context.Background() {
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

func boundNativePolicy(ctx context.Context, root State, actor string, constructor LockedNativePolicyAdapter) ProjectedNativePolicy {
	return lazyNativePolicy(func() ProjectedNativePolicy { return constructor(ctx, lockedNativePolicyBinding(root, actor)) })
}

func lazyNativePolicy(construct func() ProjectedNativePolicy) ProjectedNativePolicy {
	var policy ProjectedNativePolicy
	return func(actual State, request NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		if policy == nil {
			policy = construct()
			if policy == nil {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		return policy(actual, request)
	}
}

func lockedNativePolicyBinding(root State, actor string) LockedNativePolicyBinding {
	b := LockedNativePolicyBinding{Actor: actor, Revision: root.Revision, Sequence: root.EventSequence, Turn: root.Phase.Turn, RulesHash: root.Rules.ContentHash}
	if c := root.AIControl; c != nil {
		b.GameID, b.Version, b.ControllerRulesHash, b.CatalogHash = c.GameID, c.Version, c.RulesHash, c.CatalogHash
		if w, ok := findAIPlayerWork(c, actor); ok {
			b.OldWork = cloneNativeProgressWork(&w)
		}
	}
	return b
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
