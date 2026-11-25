package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The observer-safe relative-strength kernel can evaluate to UNKNOWN; it must
// never acquire hidden statistics to finish robot0's otherwise independent
// turn. This narrowly proves the unknown war-intention result has NO consumer
// in the admitted closed continuation: genuine personality ordinal0 directly
// selects BARBARIAN (Diplomat3649), no contact admits no diplomatic-state work,
// and no owned city/unit/army admits no military/governor action depending on it.
// It does not make WarDesire known, manufacture a boolean, skip an unimplemented
// writer, or authorize any ordinary command. Other personalities/contacts/forces
// retain the existing refusal until their uncertainty-aware consumers join.
func nativeSourceNeutralWarUncertaintyIrrelevant(ctx context.Context, state State, actor string) (bool, error) {
	r, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	p, known := playerByIDValue(state, actor)
	if !known || p.NativeIndex == nil || *p.NativeIndex != 0 || p.Controller != ControllerAI || r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion {
		return false, nil
	}
	identity, err := nativeIdentityFor(state, actor, r)
	if err != nil || identity == nil {
		return false, err
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return false, err
	}
	personality, known := program.Record("Personality", identity.PersonalityID)
	if !known || personality.Ordinal != 0 {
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
	if len(cities) != 0 || len(units) != 0 || len(armies) != 0 {
		return false, nil
	}
	if state.NativeDiplomacy == nil || state.NativeDiplomacy.Wars == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticWars(state, r); err != nil {
		return false, err
	}
	for _, other := range state.Players {
		if other.ID == actor {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, state, actor, other.ID, r)
		if err != nil {
			return false, err
		}
		if contact {
			return false, nil
		}
		// Neutral0 is deliberately outside the normal-country agreement
		// matrix. Its permanent hostility is NOT a missing/zero declaration
		// that can be synthesized into that retained history. The proof here
		// is absence of any admitted consumer, not a false never-war claim.
	}
	return true, ctx.Err()
}

// A human with no owned source resources, no normal-country war and no
// contact has no admitted autonomous military, governor or diplomatic consumer
// of UNKNOWN war intention. Human manual choices are not selected by this AI
// statistic. Preserve UNKNOWN instead of reading hidden foreign strength or
// requiring an AI factory to invent a human policy body. Any later resource,
// contact or war invalidates this proof at the next actual callback.
func nativeSourceEmptyHumanWarUncertaintyIrrelevant(ctx context.Context, state State, actor string) (bool, error) {
	return nativeSourceCountryWarNonNuclearIrrelevant(ctx, state, actor, ControllerHuman, false)
}

// Own idle armies do not alone cause a human's autonomous orders: CtpAi.cpp
// 852-908 passes Match_Resources(false) and robot-gates opportunity execution.
// Contact gates diplomatic-state/direct proposal consumers (Diplomat748-759,
// CtpGoal1001-1057). Shared governor/scheduler regard-cache calls are NOT merely
// assumed absent: every UNKNOWN peer must have known regard above COLDWAR, so
// all seven ComputeEffectiveRegard cache tests avoid DesireWarWith entirely
// (Diplomat4367-4469). No cities, pending diplomacy, automation or missing source
// orders can acquire this proof. UNKNOWN remains retained, not false/zero; this
// advances bookkeeping only and grants no body or human AI chooser authority.
func nativeSourceIdleHumanWarUncertaintyIrrelevant(ctx context.Context, state State, actor string) (bool, error) {
	return nativeSourceCountryWarNonNuclearIrrelevant(ctx, state, actor, ControllerHuman, true)
}

// An uncontacted normal robot, including one with owned cities, has the same
// regard-cache independence: governor/scheduler TestEffectiveRegard calls fill
// all seven cache bits, whose DesireWarWith branches are irrelevant above
// COLDWAR (Diplomat4367-4469). Cities add no direct DesireWarWith reader.
// NextDiplomaticState is contact-gated (Diplomat748-759); direct proposal/threat
// readers require protocol work excluded below. Its nuclear callback is NOT
// human-gated: still require actual Map/own-roster/strategy/public-regard closure,
// never an invented zero arsenal. This bookkeeping proof grants no command or
// scheduler execution and leaves the evaluated war intention UNKNOWN.
func nativeSourceIdleAIWarUncertaintyIrrelevant(ctx context.Context, state State, actor string) (bool, error) {
	independent, err := nativeSourceCountryWarNonNuclearIrrelevant(ctx, state, actor, ControllerAI, true)
	if err != nil || !independent {
		return false, err
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	if err := nativeSourceClosedAINuclearInputs(state, actor, r); err != nil {
		return false, err
	}
	return true, ctx.Err()
}

// Shared non-nuclear consumer proof. Robots MUST additionally satisfy the real
// Map/strategy/roster nuclear proof in the wrapper above; this alone cannot
// complete their source Attributes callback.
func nativeSourceCountryWarNonNuclearIrrelevant(ctx context.Context, state State, actor, controller string, allowIdle bool) (bool, error) {
	r, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	p, known := playerByIDValue(state, actor)
	if !known || (controller != ControllerHuman && controller != ControllerAI) || p.Controller != controller || p.NativeIndex == nil || *p.NativeIndex <= 0 || r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion {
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
	if (len(cities) != 0 && controller != ControllerAI) || (!allowIdle && (len(units) != 0 || len(armies) != 0)) {
		return false, nil
	}
	if (allowIdle && (len(units) != 0 || len(armies) != 0)) || controller == ControllerAI {
		if !nativeSourceIdleWarConsumerFacts(state, actor, r, units, armies) || !nativeSourceLegacyWarCacheIndependent(state, actor) {
			return false, nil
		}
	}
	if state.NativeDiplomacy == nil || state.NativeDiplomacy.Wars == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticWars(state, r); err != nil {
		return false, err
	}
	for _, other := range state.Players {
		if other.ID == actor {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, state, actor, other.ID, r)
		if err != nil {
			return false, err
		}
		if contact || (other.NativeIndex != nil && *other.NativeIndex > 0 && playersAtWar(state, actor, other.ID)) {
			return false, nil
		}
	}
	return true, ctx.Err()
}

// Shared readonly own idle-order/protocol facts. This does not establish
// regard-cache, contact, personality, nuclear or queued-source consumer closure.
func nativeSourceIdleWarConsumerFacts(state State, actor string, r *rules.RuntimeRules, units, armies []string) bool {
	return nativeSourceIdleWarConsumerFactsWithHistory(state, actor, r, units, armies, false)
}

func nativeSourceIdleWarConsumerFactsWithHistory(state State, actor string, r *rules.RuntimeRules, units, armies []string, allowCompletedSourceOffer bool) bool {
	if r.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || r.NativeArmyRosterVersion != rules.NativeArmyRosterVersion {
		return false
	}
	for _, id := range armies {
		army, known := armyByID(&state, id)
		if !known || army.NativeOrders == nil || army.NativeOrders.Version != nativeArmyOrdersVersion || !army.NativeOrders.Empty {
			return false
		}
	}
	for _, id := range units {
		u, known := unitByID(state, id)
		if !known || u.OwnerID != actor || u.Asleep || u.InSpace && !knownSourceOrbit(state, *u) {
			return false
		}
		if u.TransportID != "" {
			carrier, ok := unitByID(state, u.TransportID)
			if !ok || carrier.OwnerID != actor || carrier.TransportID != "" || !containsString(armies, carrier.ArmyID) || u.ArmyID != "" {
				return false
			}
		}
	}
	for _, order := range state.MovementOrders {
		if order.PlayerID == actor {
			return false
		}
	}
	for _, proposal := range state.Proposals {
		if proposal.FromPlayerID == actor || proposal.ToPlayerID == actor {
			return false
		}
	}
	if state.DiplomaticProtocol == nil {
		return false
	}
	for _, direction := range state.DiplomaticProtocol.Directions {
		if direction.FromPlayerID == actor || direction.ToPlayerID == actor {
			if len(direction.ActiveThreats) != 0 || direction.Latest != nil && !(allowCompletedSourceOffer && nativeSourceCompletedOfferTo(state, actor, direction)) {
				return false
			}
		}
	}
	return nativeDiplomaticParticipantFor(&state, actor) != nil
}

// Preserve the older uncontacted/AI proof's conservative cache boundary. The
// contacted-human proof independently evaluates all seven source predicates.
func nativeSourceLegacyWarCacheIndependent(state State, actor string) bool {
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil {
		return false
	}
	for _, peer := range row.Core.Peers {
		if !peer.WarDesire.Known && (!peer.RegardComplete || peer.Regard.Effective <= diplomacy.DiplomaticColdwarRegard) {
			return false
		}
	}
	return true
}
