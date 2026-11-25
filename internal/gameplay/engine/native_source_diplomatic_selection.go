package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The explicit fair-human policy leaves unresolved foreign-dependent advice
// unchanged. It is not an alternative winner, a blanket unknown-operand rule,
// or authority for a robot effect. Known candidates take the regular path.
func nativeSourceHumanDiplomaticDeferralEnabled(r *rules.RuntimeRules, actor Player) bool {
	return r.NativeHumanDiplomaticDeferralVersion == rules.NativeHumanDiplomaticDeferralVersion && actor.Controller == ControllerHuman
}

func nativeSourceRobotDiplomaticDeferralEnabled(r *rules.RuntimeRules, actor Player) bool {
	return r.NativeRobotDiplomaticDeferralVersion == rules.NativeRobotDiplomaticDeferralVersion &&
		actor.Controller == ControllerAI && actor.NativeIndex != nil && *actor.NativeIndex > 0
}

// TestPublicRegard(HOTWAR) is <= HOTWAR; outside war the treaty clamps
// never lower the exact owned public total. Effective regard is not a veto.
func nativeSourceRobotNaturalWarVetoed(peer *diplomacy.ParticipantPeer) bool {
	return peer.RegardComplete && peer.Regard.Total > diplomacy.DiplomaticHotwarRegard
}

func nativeSourceCanDeferDiplomaticSelection(state State, r *rules.RuntimeRules, actor Player, peer *diplomacy.ParticipantPeer, selected diplomacy.DiplomaticStateSelection) (bool, error) {
	if selected.DecisionKnown || peer == nil || playersAtWar(state, actor.ID, peer.PlayerID) {
		return false, nil
	}
	if nativeSourceHumanDiplomaticDeferralEnabled(r, actor) {
		return true, nil
	}
	if !nativeSourceRobotDiplomaticDeferralEnabled(r, actor) || peer.WarDesire.Known && peer.WarDesire.Value ||
		!nativeSourceRobotNaturalWarVetoed(peer) || state.DiplomaticProtocol == nil {
		return false, nil
	}
	if err := validateDiplomaticProtocol(state); err != nil {
		return false, err
	}
	for _, d := range state.DiplomaticProtocol.Directions {
		if d.FromPlayerID == actor.ID && d.ToPlayerID == peer.PlayerID && len(d.ActiveThreats) != 0 {
			// Active authority is independent of natural-war desire. Do not
			// drop a real follow-through just because the new policy is unknown.
			return false, nil
		}
	}
	return true, nil
}

func nativeSourceDiplomaticStatePriority(r *rules.RuntimeRules, id string) (int32, bool) {
	switch id {
	case "DIPLOMACY_DEFAULT":
		return 1, true
	case "DIPLOMACY_PROVOKE_WAR":
		return 75, r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion
	case "DIPLOMACY_MAKE_FRIEND":
		return 80, r.NativeKnownDiplomaticStatesVersion == rules.NativeKnownDiplomaticStatesVersion
	default:
		return 0, false
	}
}

func nativeSourceDiplomaticSelection(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) (diplomacy.DiplomaticStateSelection, int32, error) {
	var zero diplomacy.DiplomaticStateSelection
	if event.Kind != NativeSourceEventNextDiplomaticState || event.SubjectID == event.Actor || !nativeSourcePlayerScriptsExclude(runtime, "NextDiplomaticState") {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return zero, 0, ErrNativeSourceFrameUnavailable
	}
	actor, known := playerByIDValue(state, event.Actor)
	if !known {
		return zero, 0, ErrNativeSourceFrameUnavailable
	}
	peerPlayer, known := playerByIDValue(state, event.SubjectID)
	if !known || peerPlayer.NativeIndex == nil || *peerPlayer.NativeIndex <= 0 || peerPlayer.Lifecycle != PlayerActive {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	row := nativeDiplomaticParticipantFor(&state, event.Actor)
	if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastDiplomaticSchedule == nil {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, event.Actor, runtime)
	if err != nil {
		return zero, 0, err
	}
	if cursor == nil || cursor.SourceRound == nil || row.PolicyCandidates.LastDiplomaticSchedule.PlayerRound != event.PlayerRound {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	contact, err := nativeFairDiplomaticContact(context.Background(), state, event.Actor, event.SubjectID, runtime)
	if err != nil {
		return zero, 0, err
	}
	reverse, err := nativeFairDiplomaticContact(context.Background(), state, event.SubjectID, event.Actor, runtime)
	if err != nil {
		return zero, 0, err
	}
	if !contact || !reverse {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, event.SubjectID)
	if peer == nil {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	selected, err := nativeSourceDiplomaticStateSelection(context.Background(), state, event.Actor, event.SubjectID, cursor.MapAnalysis, runtime)
	if err != nil {
		return zero, 0, err
	}
	fair := actor.Controller == ControllerAI && runtime.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion
	// SelectDiplomaticState retains the best observable candidate even when a
	// higher-priority predicate lacks intelligence. Keep its estimate marker.
	if fair {
		selected.DecisionKnown = true
	}
	deferred, err := nativeSourceCanDeferDiplomaticSelection(state, runtime, actor, peer, selected)
	if err != nil {
		return zero, 0, err
	}
	if deferred {
		return selected, -1, nil
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return zero, 0, err
	}
	priority, supported := nativeSourceDiplomaticStatePriority(runtime, selected.State)
	if !supported || selected.Priority != int64(priority) || !selected.DecisionKnown || !fair && selected.State != "DIPLOMACY_DEFAULT" && selected.Incomplete {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	definition, known := program.Record("Diplomacy", selected.State)
	if !known {
		return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if !fair && actor.Controller == ControllerAI && !playersAtWar(state, event.Actor, event.SubjectID) {
		absent, err := nativeSourcePeacefulRobotEffectsAbsent(state, event, selected, runtime)
		if err != nil {
			return zero, 0, err
		}
		if !absent {
			return zero, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return selected, int32(definition.Ordinal), nil
}

// SetDiplomaticState3844–3927: exact false desire excludes natural declaration;
// the fair robot pin also accepts an independent owned public-regard veto.
// An active threat is independent and cannot be suppressed. This reader does
// not grant a callback, create an empty phase, or admit a proposal body.
func nativeSourcePeacefulRobotEffectsAbsent(state State, event NativeSourceEvent, selected diplomacy.DiplomaticStateSelection, runtime *rules.RuntimeRules) (bool, error) {
	priority, supported := nativeSourceDiplomaticStatePriority(runtime, selected.State)
	if !selected.DecisionKnown || selected.Incomplete || !supported || selected.Priority != int64(priority) || state.NativeSourceTurn == nil || state.NativeSourceTurn.HostContext == nil || state.DiplomaticProtocol == nil {
		return false, nil
	}
	if err := validateNativeSourceHostContext(state, runtime); err != nil {
		return false, err
	}
	// Inspect the complete active set, not just the latest message or threat.
	for _, direction := range state.DiplomaticProtocol.Directions {
		if direction.FromPlayerID == event.Actor && direction.ToPlayerID == event.SubjectID && len(direction.ActiveThreats) != 0 {
			return false, nil
		}
	}
	if err := validateDiplomaticProtocol(state); err != nil {
		return false, err
	}
	if nativeParticipantPolicy(&state, event.Actor) == nil {
		return false, nil
	}
	row := nativeDiplomaticParticipantFor(&state, event.Actor)
	if row == nil || row.Attributes == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastDiplomaticSchedule == nil {
		return false, nil
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, event.SubjectID)
	actor, _ := playerByIDValue(state, event.Actor)
	if peer == nil || peer.WarDesire.Value || peer.WarDesire.Estimated ||
		!peer.WarDesire.Known && !(nativeSourceRobotDiplomaticDeferralEnabled(runtime, actor) && nativeSourceRobotNaturalWarVetoed(peer)) {
		return false, nil
	}
	cursor, err := nativeParticipantCursorFor(state, event.Actor, runtime)
	if err != nil {
		return false, err
	}
	if cursor == nil || cursor.SourceRound == nil {
		return false, nil
	}
	if err := validateNativeDiplomaticAttributeSummary(state, *row, cursor); err != nil {
		return false, err
	}
	schedule := row.PolicyCandidates.LastDiplomaticSchedule
	if err := validateNativeSourceBeginCheck(state, *row, schedule, NativeSourceCallbackNextDiplomatic, runtime); err != nil {
		return false, err
	}
	attributes := row.Attributes.Callback
	// Historical validity alone permits older invocations. This reader needs
	// this exact Begin's produced Attributes and its later scheduling callback.
	currentAttributes := attributes.Actor == event.Actor && attributes.EventActor == event.Actor &&
		attributes.PlayerRound == event.PlayerRound && attributes.PlayerRound == *cursor.SourceRound &&
		attributes.ParticipantInvocation == cursor.Invocation && attributes.FrameTurn == event.Turn
	matchingSchedule := schedule.ParticipantInvocation == attributes.ParticipantInvocation &&
		schedule.PlayerRound == attributes.PlayerRound && schedule.FrameTurn == attributes.FrameTurn &&
		schedule.EventSerial == attributes.EventSerial && schedule.FrameGeneration > attributes.FrameGeneration
	if !currentAttributes || !matchingSchedule || event.Serial <= schedule.EventSerial {
		return false, nil
	}
	return true, nil
}

// Readonly policy data, not event/callback authority. Both the uncertainty proof
// and real deferred selector use actual pinned traits and current own regard.
func nativeSourceDiplomaticStateSelection(ctx context.Context, state State, actorID, peerID string, analysis *NativeParticipantMapAnalysis, runtime *rules.RuntimeRules) (diplomacy.DiplomaticStateSelection, error) {
	row := nativeDiplomaticParticipantFor(&state, actorID)
	if row == nil {
		return diplomacy.DiplomaticStateSelection{}, ErrNativeDiplomaticParticipantUnavailable
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, peerID)
	if peer == nil {
		return diplomacy.DiplomaticStateSelection{}, ErrNativeDiplomaticParticipantUnavailable
	}
	nation := nationForID(&state, nationForPlayer(state, actorID))
	if nation == nil || nation.NativeIdentity == nil {
		return diplomacy.DiplomaticStateSelection{}, ErrNativeSourceFrameUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return diplomacy.DiplomaticStateSelection{}, err
	}
	personality, known := program.Record("Personality", nation.NativeIdentity.PersonalityID)
	if !known {
		return diplomacy.DiplomaticStateSelection{}, ErrNativeSourceFrameUnavailable
	}
	has := func(field, flag string) bool {
		for _, value := range personality.Record.Values(field) {
			if value == flag {
				return true
			}
		}
		return false
	}
	traits := diplomacy.DiplomaticPersonality{Aggressive: has("Conquest", "Agressive"), Passive: has("Conquest", "Passive"), Evil: has("Alignment", "Evil"), Good: has("Alignment", "Good"), AlignmentNeutral: has("Alignment", "Neutral"), Military: has("Discovery", "Military"), Diplomatic: has("Discovery", "Diplomatic"), Economic: has("Discovery", "Economic"), Chaotic: has("Trustworthiness", "Chaotic"), Lawful: has("Trustworthiness", "Lawful")}
	var regard *int64
	if peer.RegardComplete {
		regard = &peer.Regard.Effective
	}
	relative, err := nativeDiplomaticObservedRelativeStrength(ctx, state, actorID, analysis)
	if err != nil {
		return diplomacy.DiplomaticStateSelection{}, err
	}
	return diplomacy.SelectDiplomaticState(ctx, diplomacy.DiplomaticStateObservation{ViewerID: actorID, OpponentID: peerID, Contact: true, Personality: traits, DesireWar: peer.WarDesire, Relative: relative[peerID], EffectiveRegard: regard})
}

func validateNativeDiplomaticEventReference(state State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, runtime *rules.RuntimeRules, ref *NativeSourceCallbackReference) error {
	if ref == nil || cursor == nil || cursor.SourceRound == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || runtime.NativeController == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.EventKind != NativeSourceEventNextDiplomaticState || ref.Callback != NativeSourceCallbackDiplomaticSelect || ref.CallbackOrdinal != ordinal || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.SubjectID == "" || ref.SubjectID == row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != runtime.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound source diplomatic selection")
	}
	if ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > state.Phase.Turn || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation {
		return fmt.Errorf("rebound source diplomatic selection clock")
	}
	if diplomacy.ParticipantPeerFor(&row.Core, ref.SubjectID) == nil {
		return fmt.Errorf("source diplomatic selection peer missing")
	}
	return nil
}
func validateNativeDiplomaticSelection(state State, row NativeDiplomaticParticipant, runtime *rules.RuntimeRules, cursor *NativeParticipantCursor) error {
	p := row.PolicyCandidates
	if deferred := p.LastDiplomaticDeferral; deferred != nil {
		if err := validateNativeDiplomaticEventReference(state, row, cursor, runtime, deferred); err != nil {
			return err
		}
		actor, exists := playerByIDValue(state, row.PlayerID)
		peer, peerExists := playerByIDValue(state, deferred.SubjectID)
		schedule := p.LastDiplomaticSchedule
		if !exists || !(nativeSourceHumanDiplomaticDeferralEnabled(runtime, actor) || nativeSourceRobotDiplomaticDeferralEnabled(runtime, actor)) || !peerExists || peer.NativeIndex == nil || *peer.NativeIndex <= 0 ||
			p.LastDiplomaticSelection != nil || p.DiplomaticIncomplete || !reflect.DeepEqual(p.Diplomatic, badNativeDiplomaticAIState()) ||
			schedule == nil || schedule.FrameTurn != deferred.FrameTurn || schedule.PlayerRound != deferred.PlayerRound || schedule.ParticipantInvocation != deferred.ParticipantInvocation ||
			schedule.EventSerial >= deferred.EventSerial || schedule.FrameGeneration >= deferred.FrameGeneration {
			return fmt.Errorf("unbound diplomatic deferral")
		}
		frontier := state.NativeSourceTurn.Events
		if frontier.Current != nil && frontier.Current.Serial == deferred.EventSerial {
			return fmt.Errorf("diplomatic deferral claims a live source event")
		}
		for _, pending := range frontier.Queue {
			if pending.Serial == deferred.EventSerial {
				return fmt.Errorf("diplomatic deferral claims a live source event")
			}
		}
		return nil
	}
	ref := p.LastDiplomaticSelection
	if ref == nil {
		return nil
	}
	if err := validateNativeDiplomaticEventReference(state, row, cursor, runtime, ref); err != nil {
		return err
	}
	if p.LastDiplomaticSchedule == nil || p.LastDiplomaticSchedule.PlayerRound != ref.PlayerRound || p.LastDiplomaticSchedule.EventSerial >= ref.EventSerial || p.LastDiplomaticSchedule.FrameGeneration >= ref.FrameGeneration {
		return fmt.Errorf("source selection precedes actual scheduling")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, ref.SubjectID)
	if peer == nil {
		return fmt.Errorf("source peer policy detached from selection")
	}
	priority, supported := nativeSourceDiplomaticStatePriority(runtime, peer.PolicyID)
	definition, known := program.Record("Diplomacy", peer.PolicyID)
	if !known || !supported || runtime.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion && peer.PolicyID != "DIPLOMACY_DEFAULT" && p.DiplomaticIncomplete {
		return ErrNativeSourceFrameUnavailable
	}
	expected := &NativeDiplomaticAIState{Priority: priority, DBIndex: int32(definition.Ordinal), SpyStringID: -1, AdviceStringID: -1, NewsStringID: -1, Estimated: p.DiplomaticIncomplete}
	if !reflect.DeepEqual(p.Diplomatic, expected) {
		return fmt.Errorf("unsupported source diplomatic selection result")
	}
	return nil
}

func (s *nativeSourceResolutionSession) runDiplomaticSelectionEvent() (*NativeParticipantProgressAdmission, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Events
	if p.Current == nil || p.Current.Kind != NativeSourceEventNextDiplomaticState {
		return nil, ErrNativeSourceFrameUnavailable
	}
	selected, index, err := nativeSourceDiplomaticSelection(*s.state, *p.Current, s.runtime)
	if err != nil {
		return nil, err
	}
	switch p.Current.Callback {
	case NativeSourceCallbackDiplomaticMakeFriend:
		// Reverse equal-priority PRE chronology, all privately prepared. Either
		// the default is proved, or the pinned observer policy leaves the PREs
		// unresolved and PRIMARY records a deferral, not a candidate.
		trial, err := s.cloneTrial()
		if err != nil {
			return nil, err
		}
		for _, callback := range []NativeSourceCallbackKind{NativeSourceCallbackDiplomaticProvokeWar, NativeSourceCallbackDiplomaticDefault, NativeSourceCallbackDiplomaticSelect} {
			if err := enterNativeSourceCallback(trial.state, callback); err != nil {
				return nil, err
			}
		}
		// No policy is published until PRIMARY can install the matching result
		// atomically. The current source callback permits an independent reread.
		if err := s.check(); err != nil {
			return nil, err
		}
		*s.state = *trial.state
		return nil, nil
	case NativeSourceCallbackDiplomaticSelect:
		trial, err := s.cloneTrial()
		if err != nil {
			return nil, err
		}
		var admitted *NativeParticipantProgressAdmission
		if selected.DecisionKnown {
			admitted, err = trial.runDiplomaticSetStatePrimary(selected, index)
		} else {
			err = trial.deferNativeDiplomaticState()
		}
		if err != nil {
			return nil, err
		}
		if err := s.check(); err != nil {
			return nil, err
		}
		*s.state = *trial.state
		return admitted, nil
	default:
		return nil, ErrNativeSourceFrameUnavailable
	}
}

// The real PRIMARY has no selected candidate; leave the effective policy
// untouched and record the completed deferral at this exact source event.
func (s *nativeSourceResolutionSession) deferNativeDiplomaticState() error {
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackDiplomaticSelect)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	policy := row.PolicyCandidates
	policy.Diplomatic = badNativeDiplomaticAIState()
	policy.DiplomaticIncomplete = false
	policy.LastDiplomaticSelection = nil
	policy.LastDiplomaticDeferral = &ref
	return s.finishCurrentSourceEvent()
}

// Runs only on the owned prepared handler trial. Errors cannot publish policy
// selection/phase prefixes, and read proposals cannot become mutation grants.
func (s *nativeSourceResolutionSession) runDiplomaticSetStatePrimary(selected diplomacy.DiplomaticStateSelection, index int32) (*NativeParticipantProgressAdmission, error) {
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackDiplomaticSelect)
	if err != nil {
		return nil, err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return nil, err
	}
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	peer := diplomacy.ParticipantPeerFor(&row.Core, ref.SubjectID)
	if peer == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	peer.PolicyID = selected.State
	// AI-026: omit UI advice in this headless profile. Retail MakeFriend
	// copies Provoke War's keys; these strings must not become policy data.
	// CTP-DIP-001: each peer gets its own result, never a previous winner.
	caches := row.PolicyCandidates
	caches.Diplomatic = &NativeDiplomaticAIState{Priority: int32(selected.Priority), DBIndex: index, SpyStringID: -1, AdviceStringID: -1, NewsStringID: -1, Estimated: selected.Incomplete}
	caches.DiplomaticIncomplete = selected.Incomplete
	caches.LastDiplomaticSelection = &ref
	caches.LastDiplomaticDeferral = nil
	player, _ := playerByIDValue(*s.state, s.actor)
	if player.Controller == ControllerHuman {
		return nil, s.finishCurrentSourceEvent()
	}
	policy := nativeParticipantPolicy(s.state, s.actor)
	if policy == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if policy.PolicyPhase == nil || policy.PolicyPhase.Turn < s.state.Phase.Turn {
		if err := BeginNativeDiplomaticPolicyPhase(s.ctx, s.state, s.actor); err != nil {
			return nil, err
		}
		policy = nativeParticipantPolicy(s.state, s.actor)
		policy.PolicyPhase.Source = &ref
	}
	phase := policy.PolicyPhase
	if phase.Source == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeDiplomaticPolicyPhase(*s.state, s.actor, phase); err != nil {
		return nil, err
	}
	declare, err := OwnNativeSourceWarDeclaration(s.ctx, *s.state, ref)
	if err != nil {
		return nil, err
	}
	if declare && !HasActiveWonderEffect(*s.state, ref.SubjectID, EffectCloseEmbassies) {
		admitted, err := requestNativeSourcePolicy(*s.state, s.actor, s.command, s.runtime, s.sources, s.purpose)
		if err != nil {
			return nil, err
		}
		if admitted.disposition != NativeParticipantPolicyProposeBody || admitted.proposal == nil || admitted.proposal.Type != CommandSetWar {
			return nil, ErrNativeSourceFrameUnavailable
		}
		return admitted, nil
	}
	for _, target := range phase.ConsumedTargets {
		if target == ref.SubjectID {
			return nil, s.finishCurrentSourceEvent()
		}
	}
	eligible := false
	for _, threat := range phase.Eligible {
		eligible = eligible || threat.ToPlayerID == ref.SubjectID
	}
	if !eligible {
		return nil, s.finishCurrentSourceEvent()
	}
	admitted, err := requestNativeSourcePolicy(*s.state, s.actor, s.command, s.runtime, s.sources, s.purpose)
	if err != nil {
		return nil, err
	}
	if admitted.disposition != NativeParticipantPolicyProposeBody || admitted.proposal == nil || admitted.proposal.Type != CommandDiplomaticFollowThrough {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return admitted, nil
}
