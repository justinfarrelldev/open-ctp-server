package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Contact adds human-reachable NextDiplomaticState (Diplomat748-759). Unlike
// the uncontacted proof, this must account for the shared selector's result.
// SetDiplomaticState's declaration is robot-gated (Diplomat3861), not selection.
// The explicit fair-human profile can defer an unresolved policy change without
// inventing a winner, a desire, foreign history, or an ordinary command.
func nativeSourceContactedIdleHumanWarUncertaintyIrrelevant(ctx context.Context, state State, actor string) (bool, error) {
	if ctx == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	own, known := playerByIDValue(state, actor)
	if !known || own.Controller != ControllerHuman || own.NativeIndex == nil || *own.NativeIndex <= 0 || r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion {
		return false, nil
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return false, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return false, err
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return false, err
	}
	if len(cities) != 0 || !nativeSourceIdleWarConsumerFactsWithHistory(state, actor, r, units, armies, r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion) {
		return false, nil
	}
	if state.NativeDiplomacy == nil || state.NativeDiplomacy.Wars == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticWars(state, r); err != nil {
		return false, err
	}
	independent, err := nativeSourceHumanEffectiveRegardConsumers(ctx, state, actor)
	if err != nil || !independent {
		return false, err
	}
	if !nativeSourceHumanProtocolWorkAbsent(state, actor) || !nativeSourcePlayerScriptsExclude(r, "StartNegotiations") || !nativeSourcePlayerScriptsExclude(r, "NextDiplomaticState") {
		return false, nil
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.Greetings == nil || state.NativeDiplomacy.GreetingBirth == nil {
		return false, nil
	}
	if err := validateNativeDiplomaticGreetings(state, *row); err != nil {
		return false, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return false, err
	}
	if cursor == nil {
		return false, nil
	}
	contacted := false
	for _, other := range state.Players {
		if other.ID == actor {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, state, actor, other.ID, r)
		if err != nil {
			return false, err
		}
		if other.NativeIndex == nil {
			return false, nil
		}
		if *other.NativeIndex == 0 {
			if contact {
				return false, nil
			}
			continue
		}
		if playersAtWar(state, actor, other.ID) {
			return false, nil
		}
		if !contact {
			continue
		}
		contacted = true
		// StartNegotiations3063-3075 reads THIS sender's greeting. AI->human
		// history is not human->AI history. Validated nil means never, absent UNKNOWN.
		never := false
		for _, peer := range row.Greetings.Peers {
			if peer.PlayerID == other.ID {
				never = peer.Stamp == nil
				break
			}
		}
		if !never {
			return false, nil
		}
		selected, err := nativeSourceDiplomaticStateSelection(ctx, state, actor, other.ID, cursor.MapAnalysis, r)
		if err != nil {
			return false, err
		}
		if !selected.DecisionKnown && nativeSourceHumanDiplomaticDeferralEnabled(r, own) {
			continue
		}
		// Nondefault source strings/identities remain unjoined, even if known.
		if !selected.DecisionKnown || selected.Incomplete || selected.State != "DIPLOMACY_DEFAULT" || selected.Priority != 1 {
			return false, nil
		}
	}
	return contacted, ctx.Err()
}

// TestEffectiveRegard fills all seven cache bits on its first read. Source
// ComputeEffectiveRegard4367–4469 can be independent of UNKNOWN desire even at
// COLDWAR: without a peace/ceasefire restraint, both desire completions agree.
// Use the shared three-valued kernel, not a second threshold implementation.
func nativeSourceHumanEffectiveRegardConsumers(ctx context.Context, state State, actor string) (bool, error) {
	if state.DiplomaticProtocol == nil {
		return false, nil
	}
	if err := validateDiplomaticProtocol(state); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil {
		return false, nil
	}
	for _, peer := range row.Core.Peers {
		if !peer.RegardComplete {
			return false, nil
		}
		regard := peer.Regard.Effective
		war := playersAtWar(state, actor, peer.PlayerID)
		ceasefire := NativeDiplomaticPactActive(state, actor, peer.PlayerID, "ceasefire")
		peace := NativeDiplomaticPactActive(state, actor, peer.PlayerID, "peace")
		facts := retail.EffectiveRegardFacts{Regard: &regard, War: &war, Ceasefire: &ceasefire, Peace: &peace, DesireWar: peer.WarDesire}
		independent, err := nativeSourceEffectiveRegardPredicatesKnown(ctx, facts)
		if err != nil || !independent {
			return false, err
		}
	}
	return true, ctx.Err()
}

func nativeSourceEffectiveRegardPredicatesKnown(ctx context.Context, facts retail.EffectiveRegardFacts) (bool, error) {
	thresholds := [...]int64{diplomacy.DiplomaticMinRegard, diplomacy.DiplomaticHotwarRegard, diplomacy.DiplomaticColdwarRegard, diplomacy.DiplomaticNeutralRegard, diplomacy.DiplomaticFriendRegard, diplomacy.DiplomaticAlliedRegard, diplomacy.DiplomaticMaxRegard}
	for _, threshold := range thresholds {
		result, err := retail.TestEffectiveRegard(ctx, threshold, facts)
		if err != nil {
			return false, err
		}
		if !result.Known || result.Estimated {
			return false, nil
		}
	}
	return true, ctx.Err()
}

// Own-never excludes outgoing ChooseNewProposal and its Fear/Desire/Reaction
// children. Ordinary protocol AND queued source work must separately exclude
// nproposal's 3, proposalresponse's 4, counterresponse's 6, threatresponse's 2
// and proposalanalysis's 2 direct DesireWarWith readers. A missing queue is not
// proof of absence. Only existing nonprotocol begin/policy bookkeeping is
// admitted; any new source kind must be reviewed rather than default-allowed.
func nativeSourceHumanProtocolWorkAbsent(state State, actor string) bool {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Queue == nil || h.Director == nil || h.Director.Queue == nil || len(h.Director.Queue) != 0 || h.Director.Held != nil {
		return false
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.Negotiations != nil && row.Negotiations.OutstandingProposals != 0 {
		return false
	}
	safe := func(e NativeSourceEvent) bool {
		if e.Actor != actor {
			return false
		}
		switch e.Kind {
		// These source begin handlers do not create diplomatic protocol effects;
		// no-city/idle rosters separately exclude governor/military work. Scripts
		// retain their ordinary handler-specific pinned absence/admission guards.
		case NativeSourceEventBeginTurn, NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience,
			NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn, NativeSourceEventBeginAllCities,
			NativeSourceEventBeginProduction, NativeSourceEventBeginSupport, NativeSourceEventBeginImprovements,
			NativeSourceEventUnitVision, NativeSourceEventCityVision, NativeSourceEventBeginAgreements, NativeSourceEventResetMovement,
			NativeSourceEventAttemptRevolt, NativeSourceEventBeginEndGame, NativeSourceEventBeginUnit,
			NativeSourceEventBeginArmy, NativeSourceEventBeginGovernment, NativeSourceEventFinishBegin,
			NativeSourceEventNextStrategicState, NativeSourceEventNextDiplomaticState:
			return true
		default:
			return false
		}
	}
	if h.Events.Current != nil && !safe(*h.Events.Current) {
		return false
	}
	for _, e := range h.Events.Queue {
		if !safe(e) {
			return false
		}
	}
	return true
}
