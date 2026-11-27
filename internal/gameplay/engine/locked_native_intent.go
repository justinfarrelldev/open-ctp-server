package engine

import (
	"context"
	"fmt"
	"reflect"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// LockedNativeDecisionInput is an observation of one actual callback. No
// world, forecast handle, mutable rules graph or request origin leaves the
// engine. The program exposes only immutable static policy and owned reads.
type LockedNativeDecisionInput struct {
	Callback            NativeSourceCallbackReference
	Cursor              NativeParticipantCursor
	Identity            *NativePlayerIdentity
	Diplomacy           *NativeDiplomaticParticipant
	OldWork             *AIPlayerWork
	ControllerVersion   string
	GameID              int64
	Revision, Sequence  int64
	Turn                int
	Program             *rules.OriginalAIProgram
	Fiscal              *OwnFiscalRatesProjection
	Government          *LockedGovernmentDecisionInput
	Research            *LockedResearchDecisionInput
	Readiness           string
	Social              *EconomicSocialSettings
	GovernmentID        string
	Expectations        EconomicSocialSettings
	SliderSearch        *EconomicSocialSettings
	ObservedCityID      string
	MayAdvise           bool
	MayAdviseFiscalRate bool
	Matching            *NativeSourceMatchingTask
}

// A declined input takes the original factory at the original callback. An
// explicit Unavailable or KnownNone is a decision, not a fallback request.
type LockedNativeIntentChooser func(LockedNativeDecisionInput) (LockedNativeIntent, bool, error)

type LockedNativeIntent struct {
	Disposition NativeParticipantPolicyDisposition
	Body        *NativeParticipantPolicyBody
}

type lockedNativeIntentOffer struct {
	scope    NativeParticipantProgressRequest
	command  Command
	consumed atomic.Bool
}

func (p *NativeCommandPrefix) consumeIntentOffer(request NativeParticipantProgressRequest, purpose nativeParticipantProgressPurpose) *NativeParticipantPolicyBody {
	if p == nil || !p.resumed || p.intentOffer == nil {
		return nil
	}
	offer := p.intentOffer
	p.intentOffer = nil
	cmd := request.Command
	request.origin, request.ProposedWork, request.Command = nil, nil, Command{}
	if offer.consumed.Swap(true) || purpose != nativeParticipantExecute || !reflect.DeepEqual(request, offer.scope) || !reflect.DeepEqual(cmd, offer.command) {
		return nil
	}
	return &NativeParticipantPolicyBody{Type: cmd.Type, CommandID: cmd.ID, Payload: cmd.Payload, Work: cmd.AI}
}

type lockedNativeIntentRoute struct {
	mapIntent lockedMapIntent
	chooser   LockedNativeIntentChooser
	prefix    *NativeCommandPrefix
	root      lockedNativeIntentRoot
	escaped   bool // an unrestricted factory has received the live world
}

type lockedNativeIntentRoot struct {
	actor, version, rulesHash, catalogHash string
	gameID, revision, sequence             int64
	turn                                   int
	oldWork                                *AIPlayerWork
}

func newLockedNativeIntentRoute(state State, actor string, chooser LockedNativeIntentChooser, prefix *NativeCommandPrefix) *lockedNativeIntentRoute {
	if state.AIControl == nil || state.Rules.ContentHash != state.AIControl.RulesHash {
		return &lockedNativeIntentRoute{}
	}
	var old *AIPlayerWork
	if work, ok := findAIPlayerWork(state.AIControl, actor); ok {
		old = cloneNativeProgressWork(&work)
	}
	root := lockedNativeIntentRoot{actor: actor, version: state.AIControl.Version, rulesHash: state.Rules.ContentHash, catalogHash: state.AIControl.CatalogHash, gameID: state.AIControl.GameID, revision: state.Revision, sequence: state.EventSequence, turn: state.Phase.Turn, oldWork: old}
	return &lockedNativeIntentRoute{chooser: chooser, prefix: prefix, root: root}
}

func (root lockedNativeIntentRoot) matches(state State, req NativeParticipantProgressRequest) bool {
	if state.AIControl == nil || root.actor != req.Cursor.PlayerID || root.version != state.AIControl.Version || root.rulesHash != req.RulesHash || root.rulesHash != state.Rules.ContentHash || root.rulesHash != state.AIControl.RulesHash || root.catalogHash != req.CatalogHash || root.gameID != req.GameID || root.revision != req.Revision || root.sequence != req.Sequence || root.turn != req.Turn || !reflect.DeepEqual(root.oldWork, req.OldWork) {
		return false
	}
	return req.Command.ActorPlayerID == "" || req.Command.ActorPlayerID == root.actor
}

func lockedDecisionInputHeader(request NativeParticipantProgressRequest, version string) LockedNativeDecisionInput {
	copy := cloneNativeProgressRequest(request)
	return LockedNativeDecisionInput{Callback: *copy.SourceCallback, Cursor: copy.Cursor, OldWork: copy.OldWork, ControllerVersion: version, GameID: copy.GameID, Revision: copy.Revision, Sequence: copy.Sequence, Turn: copy.Turn}
}

func lockedNativeDecisionInput(state State, r *rules.RuntimeRules, request NativeParticipantProgressRequest) (LockedNativeDecisionInput, bool) {
	var zero LockedNativeDecisionInput
	if state.AIControl == nil || r == nil || r.NativeController == nil || r.NativeController.Version != rules.NativeParticipantLifecycleVersion || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || state.Phase.Mode != "sequential" || state.Terminal.Ended || NativeSourceAIProposalRecipient(state) == request.Cursor.PlayerID {
		return zero, false
	}
	actor := request.Cursor.PlayerID
	p, ok := playerByIDValue(state, actor)
	if !ok || p.Controller != ControllerAI || p.Lifecycle != PlayerActive {
		return zero, false
	}
	neutral := isBarbarianPlayer(state, actor)
	if neutral && (p.NativeIndex == nil || *p.NativeIndex != 0 || request.SourceCallback.Callback == NativeSourceCallbackMatchResources) {
		return zero, false
	}
	n := nationForID(&state, p.NationID)
	if n == nil || !reflect.DeepEqual(n.NativeParticipant, &request.Cursor) || request.Command.ActorPlayerID != "" && request.Command.ActorPlayerID != actor {
		return zero, false
	}
	switch request.SourceCallback.Callback {
	case NativeSourceCallbackGovernment, NativeSourceCallbackResearch, NativeSourceCallbackPublicWorks, NativeSourceCallbackScience, NativeSourceCallbackBeginReadiness, NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch, NativeSourceCallbackMatchResources, NativeSourceCallbackPlayerEnd:
	default:
		return zero, false
	}
	// The ordinary projection validated this entire candidate. Reopen all its
	// non-turn invariants, but the turn was admitted immediately before this
	// call and no writer, unrestricted poll or factory has intervened.
	if err := validateStateAfterSourceTurn(state, r, true); err != nil {
		return zero, false
	}
	observation, ok := lockedPolicyObservation(state, actor, r)
	if !ok {
		return zero, false
	}
	in := lockedDecisionInputHeader(request, state.AIControl.Version)
	program, err := r.NativeController.Program()
	if err != nil {
		return zero, false
	}
	programCopy := *program
	in.Program = &programCopy
	in.Identity, err = nativeIdentityFor(state, actor, r)
	if err != nil || in.Identity == nil {
		return zero, false
	}
	in.Diplomacy, err = ownNativeDiplomaticParticipant(state, actor, r)
	if err != nil {
		return zero, false
	}
	in.MayAdvise = lockedPolicyMayAdvise(state, actor)
	if neutral {
		// Robot zero advertises country orders only at its own current BeginTurn callback.
		// In particular Readiness is not a country exception to the ordinary blacklist.
		kind := nativeBarbarianCountryCommand(in.Callback.Callback)
		in.MayAdvise = in.MayAdvise && in.Callback.EventKind == NativeSourceEventBeginTurn && kind != ""
		in.MayAdviseFiscalRate = in.MayAdvise && (kind == CommandSetScienceRate || kind == CommandSetPublicWorksRate)
	}

	switch in.Callback.Callback {
	case NativeSourceCallbackGovernment:
		in.Government = lockedGovernmentInput(*n, state, actor, observation, observation.inspector)
		if in.Government == nil {
			return zero, false
		}
	case NativeSourceCallbackResearch:
		in.Research = lockedResearchInput(*n, state, actor, observation.inspector)
	case NativeSourceCallbackPublicWorks, NativeSourceCallbackScience:
		in.Fiscal = (&Inspector{state: state, runtime: r}).OwnFiscalRates(actor)
		if in.Fiscal == nil {
			return zero, false
		}
	case NativeSourceCallbackBeginReadiness:
		in.Readiness = n.Readiness
	case NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch:
		g, ok := r.Government(n.GovernmentID)
		if !ok || n.Workday == nil || n.Wages == nil || n.Rations == nil {
			return zero, false
		}
		in.GovernmentID = n.GovernmentID
		in.Social = &EconomicSocialSettings{*n.Workday, *n.Wages, *n.Rations}
		in.Expectations = EconomicSocialSettings{g.WorkdayExpectation, g.WagesExpectation, g.RationsExpectation}
		in.ObservedCityID = observation.ownCityID
		if in.Callback.Callback == NativeSourceCallbackSliderSearch {
			social, ok := lockedNativeSliderSearch(in, observation)
			if !ok {
				return zero, false
			}
			in.SliderSearch = &social
		}
	case NativeSourceCallbackMatchResources:
		options, err := matchOptionsAtReference(state, in.Callback, r)
		if err != nil || options.Task == nil || options.Task.SupportAction != nil || options.Refuel != nil || options.Bombard != nil || options.Strategic != nil {
			return zero, false
		}
		unit, ok := unitByID(state, options.Task.UnitID)
		if !ok || unit.OwnerID != actor {
			return zero, false
		}
		task := *options.Task
		in.Matching = &task
	case NativeSourceCallbackPlayerEnd:
		if in.Callback.EventKind != NativeSourceEventEndTurn {
			return zero, false
		}
	}
	return in, true
}

func lockedPolicyMayAdvise(state State, actor string) bool {
	if state.Policy.Stage == turns.StageSourceReplay {
		if selected, _ := NativePlanningAIWorkerActor(state); selected == actor {
			return true
		}
	}
	if state.Phase.ResolutionLocked {
		return NativePlanningConflictActor(state, actor)
	}
	return state.Phase.ActivePlayerIndex >= 0 && state.Phase.ActivePlayerIndex < len(state.Phase.ActivePlayerOrder) && state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex] == actor
}

// Retain the fallible observations the narrow legacy projections protected.
// If any producer cannot supply a value, let the original projection/factory
// report its first error. No Inspector or world-backed closure is returned.
type lockedPolicyObservations struct {
	inspector *Inspector
	memory    map[string]int
	visible   map[string]bool
	rows      []int
	ownCityID string
}

func lockedPolicyObservation(state State, actor string, runtime *rules.RuntimeRules) (lockedPolicyObservations, bool) {
	var zero lockedPolicyObservations
	var observedCityID string
	ctx := context.Background()
	state, err := WithQueueIdentities(state)
	if err != nil {
		return zero, false
	}
	inspector, err := inspectorWithRuntime(ctx, state, runtime, nil)
	if err != nil {
		return zero, false
	}
	version, err := rules.DefinitionsVersion(state.Rules.Definitions)
	if err != nil || version != rules.CTP2CompatibilityVersion {
		return zero, false
	}
	memory := make(map[string]int)
	for i, f := range state.Fog {
		if f.PlayerID == actor {
			memory[f.TileID] = i
		}
	}
	visible, rows := ObserverTileRows(state, actor, memory)
	ids := make([]string, 0, len(visible))
	for id := range visible {
		ids = append(ids, id)
	}
	if inspector.PrepareTileInspections(ctx, ids) != nil || !inspector.CurrentPlanningCellsAvailable(actor, visible, rows) {
		return zero, false
	}
	if _, err := inspector.GlobalPollution(ctx); err != nil {
		return zero, false
	}
	if state.NativePhysicalOrder != nil {
		if _, err := inspector.OwnNativePhysicalOrder(actor); err != nil {
			return zero, false
		}
	}
	if _, err := inspector.OwnNativeLifecycleCursor(actor); err != nil {
		return zero, false
	}
	if _, err := inspector.OwnCommandQueue(ctx, actor); err != nil {
		return zero, false
	}
	if _, err := inspector.OwnNativeDiplomaticGenesis(actor); err != nil {
		return zero, false
	}
	if _, err := inspector.OwnNativeStrategicCityMetrics(ctx, actor); err != nil {
		return zero, false
	}
	for _, i := range rows {
		id := state.Tiles[i].ID
		if n, ok := memory[id]; ok && !visible[id] && state.Fog[n].CityID != "" && state.Fog[n].CityOwnerID == actor {
			observedCityID = state.Fog[n].CityID
		}
	}
	for _, c := range state.Cities {
		if c.OwnerID == actor && visible[c.TileID] {
			observedCityID = c.ID
			quote, err := inspector.OwnNativeBuildingSales(ctx, actor, c.ID)
			if err != nil || !validLockedSaleQuote(quote, state, actor, c.ID) {
				return zero, false
			}
		}
	}
	return lockedPolicyObservations{inspector: inspector, memory: memory, visible: visible, rows: rows, ownCityID: observedCityID}, true
}

func validLockedSaleQuote(quote *NativeBuildingSaleQuote, state State, actor, city string) bool {
	if quote == nil {
		return true
	}
	if quote.PlayerID != actor || quote.CityID != city || quote.RulesHash != state.Rules.ContentHash || quote.Revision != state.Revision || quote.Turn != state.Phase.Turn || quote.Options == nil || len(quote.Options) > 65536 {
		return false
	}
	seen := make(map[string]bool, len(quote.Options))
	for _, option := range quote.Options {
		if option.BuildingID == "" || option.Gold < 0 || seen[option.BuildingID] {
			return false
		}
		seen[option.BuildingID] = true
	}
	return true
}

// Scope was built by the actual handler, preserving its original runtime and
// reference admission. The chooser receives no alias capable of changing it.
// A decline reaches the original unrestricted factory exactly once.
func (route *lockedNativeIntentRoute) choose(scope nativeSourceCallbackScope, r *rules.RuntimeRules, origin *nativeParticipantProgressOrigin) (*NativeParticipantProgressAdmission, bool, error) {
	if route == nil || route.escaped || route.chooser == nil {
		return nil, false, nil
	}
	state, request := origin.state, origin.scope
	if !route.root.matches(state, request) {
		route.prefix.discardIntentOffer()
		return nil, false, nil
	}
	pinned, err := readOnlyRuntimeForState(state)
	if err != nil || !rules.EqualRuntimeRules(r, pinned) {
		route.prefix.discardIntentOffer()
		return nil, false, nil
	}
	if body := route.prefix.consumeIntentOffer(request, origin.purpose); body != nil {
		return bindLockedNativeIntent(origin, scope, LockedNativeIntent{Disposition: NativeParticipantPolicyProposeBody, Body: body})
	}
	if request.SourceCallback.Callback == NativeSourceCallbackMapAnalysis && route.mapIntent != nil {
		return route.chooseMap(origin)
	}
	input, ok := lockedNativeDecisionInput(state, pinned, request)
	if !ok {
		return nil, false, nil
	}
	intent, handled, err := route.chooser(input)
	if err != nil || !handled {
		return nil, handled, err
	}
	return bindLockedNativeIntent(origin, scope, intent)
}

func bindLockedNativeIntent(origin *nativeParticipantProgressOrigin, scope nativeSourceCallbackScope, intent LockedNativeIntent) (*NativeParticipantProgressAdmission, bool, error) {
	if intent.Body != nil && !lockedIntentBodyKind(origin.state, scope.ref, intent.Body.Type) {
		return nil, true, fmt.Errorf("source intent body does not belong to actual callback")
	}
	a, err := policyAdmissionAtScope(origin, scope, intent.Disposition, intent.Body)
	if a != nil {
		a.lockedIntent = true
	}
	return a, true, err
}

func lockedIntentBodyKind(state State, ref NativeSourceCallbackReference, kind string) bool {
	if isBarbarianPlayer(state, ref.Actor) {
		if ref.Callback == NativeSourceCallbackPlayerEnd {
			return kind == CommandPass && ref.EventKind == NativeSourceEventEndTurn
		}
		return ref.EventKind == NativeSourceEventBeginTurn && kind != "" && kind == nativeBarbarianCountryCommand(ref.Callback)
	}
	switch ref.Callback {
	case NativeSourceCallbackGovernment:
		return kind == CommandSetGovernment
	case NativeSourceCallbackResearch:
		return kind == CommandSetResearch
	case NativeSourceCallbackBeginReadiness:
		return kind == CommandSetReadiness
	case NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch:
		return kind == CommandSetSocialPolicy
	case NativeSourceCallbackMatchResources:
		return kind == CommandMoveUnit || kind == CommandFoundCity
	case NativeSourceCallbackPlayerEnd:
		return kind == CommandPass
	}
	return false
}

func (a *NativeParticipantProgressAdmission) verifyIntentCallback(state State) error {
	scope := a.origin.scope
	ref := scope.SourceCallback
	if ref == nil || state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	pinned, err := readOnlyRuntimeForState(state)
	if err != nil {
		return err
	}
	actual, err := callbackReferenceForValidatedTurn(state, scope.Cursor.PlayerID, ref.Callback, pinned)
	if err != nil {
		return err
	}
	if actual != *ref {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (route *lockedNativeIntentRoute) beforeUnrestrictedFactory() {
	if route != nil {
		route.escaped = true
		route.prefix.discardIntentOffer()
	}
}

func (p *NativeCommandPrefix) discardIntentOffer() {
	if p != nil && p.intentOffer != nil {
		p.intentOffer.consumed.Store(true)
		p.intentOffer = nil
	}
}

func policySourcesAtContext(sources Sources, ctx context.Context) Sources {
	if ctx != context.Background() {
		// A poll in a borrowed context can invalidate the proof even if it
		// returns the session to Background before the actual factory.
		sources.lockedNativeIntent.beforeUnrestrictedFactory()
	}
	return sources
}
