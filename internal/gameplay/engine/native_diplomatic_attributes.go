package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Reports a detected positive only, not certified absence/complete foreign
// army or cargo knowledge. Missing public capabilities cannot create a positive.
func hasNativeObservedIncursion(ctx context.Context, state State, runtime *rules.RuntimeRules, actor, peer string, visible map[string]bool) (bool, error) {
	if ctx == nil || runtime == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	type observedArmyKey struct{ army, singleton, tile string }
	type observedCharacterization struct{ nuclear, threatening bool }
	groups := map[observedArmyKey]observedCharacterization{}
	for _, unit := range state.Units {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		// Projection never discloses a foreign loaded unit. Cell visibility or
		// map-sharing intelligence must not turn its private cargo type into an
		// incursion. Capacity alone likewise proves no current loaded threat.
		if unit.OwnerID != peer || unit.TransportID != "" || !visible[unit.TileID] || !MovementUnitVisible(state, actor, visible, unit) {
			continue
		}
		tile, known := tileByID(state, unit.TileID)
		if !known || !visible[unit.TileID] || tile.OwnerID != actor {
			continue
		}
		definition, known := runtime.Unit(unit.TypeID)
		if !known || definition.OriginalClass == nil || definition.OriginalClass.Version != rules.OriginalUnitClassVersion {
			continue
		}
		key := observedArmyKey{army: unit.ArmyID, tile: unit.TileID}
		if key.army == "" {
			key.singleton = unit.ID
		}
		character := groups[key]
		// ArmyData::CharacterizeArmy7723+ resets ALL capabilities and breaks
		// at any nuclear member. Any observed nuclear member proves that reset
		// independent of observation ordering. Hidden cargo/other private members
		// cannot supply or suppress this observer's public characterization.
		character.nuclear = character.nuclear || definition.OriginalClass.Nuclear
		character.threatening = character.threatening || definition.Attack > 0 || definition.ZOC || definition.OriginalClass.CanCaptureCity || definition.OriginalClass.CanBombard
		groups[key] = character
	}
	for _, character := range groups {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if character.threatening && !character.nuclear {
			return true, nil
		}
	}
	// Source HasCargo can independently make a nuclear army a threat, but no
	// authorized loaded-manifest observation is supplied here. Capacity, hidden
	// TransportID units and canonical foreign cargo lists must not prove it.
	return false, nil
}

func nativeDiplomaticWarFacts(analysis *NativeParticipantMapAnalysis, peer diplomacy.ParticipantPeer, clock *nativeSourceWarClock, actor string, war bool, exactEmptyCityRisk bool) (diplomacy.DiplomaticWarFacts, error) {
	facts := diplomacy.DiplomaticWarFacts{EffectiveRegard: &peer.Regard.Effective, Trust: &peer.Trust}
	if analysis != nil {
		for _, risk := range analysis.PeerRisks {
			if risk.PlayerID == peer.PlayerID && risk.Percent != nil {
				value := *risk.Percent
				facts.CitiesAtRisk, facts.RiskEstimated = &value, risk.Estimated
				break
			}
		}
	}
	if exactEmptyCityRisk && nativeSourceHasProvenEmptyCityRisk(analysis, actor) {
		zero := int64(0)
		facts.CitiesAtRisk, facts.RiskEstimated = &zero, false
	}
	peace, atWar, known, err := clock.durations(actor, peer.PlayerID, war)
	if err != nil {
		return facts, err
	}
	if known {
		peaceRounds, warRounds := int64(peace), int64(atWar)
		facts.TurnsAtPeace, facts.TurnsAtWar = &peaceRounds, &warRounds
	}
	if !peer.RegardComplete {
		facts.EffectiveRegard = nil
	}
	if !peer.TrustComplete {
		facts.Trust = nil
	}
	return facts, nil
}

// AtRiskCitiesValue's city loop contributes nothing if the own city roster is
// empty, irrespective of the opponent arsenal. The original division only
// occurs for positive own value (otherwise it returns 100), so do not infer
// zero from a missing, incomplete, estimated, or zero denominator.
func nativeSourceHasProvenEmptyCityRisk(analysis *NativeParticipantMapAnalysis, actor string) bool {
	if analysis == nil || analysis.Callback.Actor != actor || analysis.OwnCityCount == nil || *analysis.OwnCityCount != 0 {
		return false
	}
	for _, total := range analysis.PeerTotals {
		if total.PlayerID == actor {
			return total.Value > 0 && !total.ValueIncomplete && !total.Estimated
		}
	}
	return false
}

// The complete OWN ordinary war matrix supplies membership, and retained native
// slots supply source first ties. Relative facts must be authorized observations;
// nil/missing entries stay unknown, never read from another country's cache.
func nativeSourceBestEnemySelection(state State, actor string, relative map[string]diplomacy.DiplomaticStrengthKnowledge) (diplomacy.DiplomaticEnemySelection, error) {
	cohort, err := nativeDiplomaticParticipantCohort(state)
	if err != nil {
		return diplomacy.DiplomaticEnemySelection{}, err
	}
	if _, known := playerByIDValue(state, actor); !known {
		return diplomacy.DiplomaticEnemySelection{}, ErrNativeDiplomaticParticipantUnavailable
	}
	opponents := []diplomacy.DiplomaticWarOpponent{}
	for _, player := range cohort {
		if player.ID == actor {
			continue
		}
		opponents = append(opponents, diplomacy.DiplomaticWarOpponent{PlayerID: player.ID, AtWar: playersAtWar(state, actor, player.ID), Barbarian: *player.NativeIndex == 0, Relative: relative[player.ID]})
	}
	return diplomacy.SelectObservedWarEnemy(actor, opponents)
}

// ComputeAllDesireWarWith is a FINAL pass over all born slots, unlike the
// contact/liveness-gated trust/incursion loop. Unknown authorized intelligence
// stays independently unknown; a stale cached decision is never kept by a gate.
func updateNativeDiplomaticWarDesires(ctx context.Context, state State, row *NativeDiplomaticParticipant, analysis *NativeParticipantMapAnalysis, clock *nativeSourceWarClock, traits diplomacy.DiplomaticPersonality, exactEmptyCityRisk bool) error {
	if ctx == nil || row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The same real Map callback can carry observed force-cost bounds. Only a
	// category invariant over every completion is known, explicitly estimated.
	// Missing/ambiguous bounds remain UNKNOWN, never hidden foreign stats.
	relative, err := nativeDiplomaticObservedRelativeStrength(ctx, state, row.PlayerID, analysis)
	if err != nil {
		return err
	}
	best, err := nativeSourceBestEnemySelection(state, row.PlayerID, relative)
	if err != nil {
		return err
	}
	for n := range row.Core.Peers {
		if err := ctx.Err(); err != nil {
			return err
		}
		peer := &row.Core.Peers[n]
		other, known := playerByIDValue(state, peer.PlayerID)
		if !known || other.NativeIndex == nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if *other.NativeIndex == 0 {
			peer.WarDesire = diplomacy.DiplomaticKnown(true)
			continue
		}
		facts, err := nativeDiplomaticWarFacts(analysis, *peer, clock, row.PlayerID, playersAtWar(state, row.PlayerID, peer.PlayerID), exactEmptyCityRisk)
		if err != nil {
			return err
		}
		facts.Relative = relative[peer.PlayerID]
		facts.LastHotwarAttackAge = nativeSourceLastHotwarAttackAge(state, *row, peer.PlayerID)
		if selected := best.Allows(peer.PlayerID); selected.Known {
			value := selected.Value
			facts.BestHotwarEnemy, facts.BestEnemyEstimated = &value, selected.Estimated
		}
		peer.WarDesire, err = diplomacy.ComputeDiplomaticWarDesire(ctx, traits, facts)
		if err != nil {
			return err
		}
	}
	return nil
}

// tryCompleteNativeSourceAttributes completes the actual source callback ONLY
// when every written result is known. A source expression whose result is known
// despite an irrelevant unknown operand is allowed (e.g. a non-war peer cannot
// be the best hotwar enemy). Missing route/history/strength facts that affect a
// result remain unavailable; their partial numeric cache cannot advance a frame.
//
// Preparation owns only the diplomatic cache and source header. In particular,
// the research-body continuation may publish Map without publishing ANY partial
// Attributes writes. There is no serialized "complete" flag or caller proof.
func tryCompleteNativeSourceAttributes(ctx context.Context, state *State) (bool, error) {
	if ctx == nil || state == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	actor := state.NativeSourceTurn.Events.SelectedActor
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackDiplomatAttributes)
	if err != nil {
		return false, err
	}
	candidate := *state
	if err := UpdateNativeDiplomaticAttributeCaches(ctx, &candidate, ref); err != nil {
		if errors.Is(err, errNativeWonderEffectUnavailable) {
			return false, nil
		}
		return false, err
	}
	row := nativeDiplomaticParticipantFor(&candidate, actor)
	if row == nil || row.Attributes == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	summary := row.Attributes
	if summary.FriendCount == nil || summary.EnemyCount == nil || summary.TradeValues == nil {
		return false, nil
	}
	if summary.FriendPower == nil || summary.EnemyThreat == nil {
		// These estimates feed only ComputeMotivations. The fair policy
		// propagates missing power to unavailable motives, and an eligible
		// negotiation cannot traverse an unavailable motive list. Preserve
		// the independent count and trust results without inventing power.
		runtime, err := readOnlyRuntimeForState(candidate)
		if err != nil || runtime.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion {
			return false, err
		}
	}
	for _, value := range *summary.TradeValues {
		if value.TradeValue == nil {
			return false, nil
		}
	}
	runtime, err := readOnlyRuntimeForState(candidate)
	if err != nil {
		return false, err
	}
	owner, _ := playerByIDValue(candidate, actor)
	deferRobotWar := nativeSourceRobotDiplomaticDeferralEnabled(runtime, owner)
	for _, peer := range row.Core.Peers {
		if !peer.TrustComplete || !peer.RegardComplete || peer.LastIncursion == nil {
			return false, nil
		}
		if !peer.WarDesire.Known {
			if deferRobotWar {
				// Carry the real UNKNOWN to the decision points. Incursion,
				// war/threat effects and negotiations still enforce their own inputs.
				continue
			}
			irrelevant, err := nativeSourceNeutralWarUncertaintyIrrelevant(ctx, candidate, actor)
			if err != nil {
				return false, err
			}
			if !irrelevant {
				irrelevant, err = nativeSourceEmptyHumanWarUncertaintyIrrelevant(ctx, candidate, actor)
				if err != nil {
					return false, err
				}
			}
			if !irrelevant {
				irrelevant, err = nativeSourceIdleHumanWarUncertaintyIrrelevant(ctx, candidate, actor)
				if err != nil {
					return false, err
				}
			}
			if !irrelevant {
				irrelevant, err = nativeSourceContactedIdleHumanWarUncertaintyIrrelevant(ctx, candidate, actor)
				if err != nil {
					return false, err
				}
			}
			if !irrelevant {
				irrelevant, err = nativeSourceIdleAIWarUncertaintyIrrelevant(ctx, candidate, actor)
				if err != nil {
					return false, err
				}
			}
			if !irrelevant {
				return false, nil
			}
			// Retain the actual evaluated UNKNOWN, never substitute false/zero.
		}
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatPiracy); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	state.NativeDiplomacy, state.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return true, nil
}

// UpdateNativeDiplomaticAttributeCaches updates this actor's canonical numeric
// cache at the real UpdateAttributes callback. A physical frame, private Core,
// logical year or caller-selected amount cannot supply callback authority.
// This does NOT consume/complete the source event. The dispatcher must verify
// all result knownness via tryCompleteNativeSourceAttributes before advancing.
func UpdateNativeDiplomaticAttributeCaches(ctx context.Context, s *State, ref NativeSourceCallbackReference) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackDiplomatAttributes, ref.Actor); err != nil {
		return err
	}
	clock, err := CurrentNativeSourceClock(*s)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceClock(*s, clock, NativeSourceCallbackDiplomatAttributes, ref.Actor); err != nil {
		return err
	}
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeDiplomaticParticipantSelected(runtime) {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return err
	}
	analysis, err := nativeDiplomaticMapForAttributes(*s, ref)
	if err != nil {
		return err
	}
	candidate := *s
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	row := nativeDiplomaticParticipantFor(&candidate, ref.Actor)
	if row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	legacyApplied := row.LastCallback != nil && row.LastCallback.Callback == NativeSourceCallbackDiplomatAttributes && row.LastCallback.EventSerial == ref.EventSerial && row.LastCallback.ParticipantInvocation == ref.ParticipantInvocation
	summaryApplied := row.Attributes != nil && row.Attributes.Callback.EventSerial == ref.EventSerial && row.Attributes.Callback.ParticipantInvocation == ref.ParticipantInvocation
	if legacyApplied || summaryApplied {
		return fmt.Errorf("diplomatic attributes callback already applied")
	}
	summary, err := computeNativeDiplomaticAttributeSummaryWithContact(ctx, candidate, *row, analysis, func(peer string) (bool, error) {
		return nativeSourceHasContactWith(ctx, candidate, ref.Actor, peer, runtime)
	})
	if err != nil {
		return err
	}
	summary.Callback = ref
	tradeValues, err := computeNativeDiplomaticTradeValues(ctx, candidate, runtime, ref.Actor)
	if err != nil {
		return err
	}
	summary.TradeValues = &tradeValues
	row.Attributes = &summary
	if row.Core.CacheGeneration == math.MaxUint64 {
		return fmt.Errorf("diplomatic cache generation exhausted")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	identity, err := nativeIdentityFor(candidate, ref.Actor, runtime)
	if err != nil || identity == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	personality, known := program.Record("Personality", identity.PersonalityID)
	if !known {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	has := rules.OriginalPersonalityPredicate(personality.Record)
	traits := diplomacy.DiplomaticPersonality{Aggressive: has("Conquest", "Agressive"), ConquestNeutral: has("Conquest", "Neutral"), Passive: has("Conquest", "Passive"), Good: has("Alignment", "Good"), AlignmentNeutral: has("Alignment", "Neutral"), Evil: has("Alignment", "Evil"), Chaotic: has("Trustworthiness", "Chaotic"), Lawful: has("Trustworthiness", "Lawful"), Military: has("Discovery", "Military"), Diplomatic: has("Discovery", "Diplomatic"), Economic: has("Discovery", "Economic")}
	warClock, err := prepareNativeSourceWarClock(candidate, runtime)
	if err != nil {
		return err
	}
	visible := MovementSight(candidate, ref.Actor, false)
	for n := range row.Core.Peers {
		if err := ctx.Err(); err != nil {
			return err
		}
		peer := &row.Core.Peers[n]
		other, known := playerByIDValue(candidate, peer.PlayerID)
		if !known || other.NativeIndex == nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if *other.NativeIndex == 0 || other.Lifecycle != PlayerActive {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, candidate, ref.Actor, peer.PlayerID, runtime)
		if err != nil {
			return err
		}
		peer.Contact = contact
		if !peer.Contact {
			continue
		}
		policy, err := program.Diplomacy(peer.PolicyID)
		if err != nil {
			return err
		}
		bonus := func(key string) error {
			raw, present := policy.Scalar(key)
			if !present {
				return nil
			}
			delta, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return err
			}
			peer.Trust, err = diplomacy.ApplyDiplomaticTrustChange(peer.Trust, delta)
			return err
		}
		if peer.TrustComplete && (NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "military-pact") || NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "pollution-pact") || NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "research-pact") || NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "alliance")) {
			if err := bonus("HasPactTrustBonus"); err != nil {
				return err
			}
		}
		if peer.TrustComplete && peer.Trust < 520 && (NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "peace") || NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "ceasefire")) {
			if err := bonus("NoWarTrustBonus"); err != nil {
				return err
			}
		}
		// Follow-through uses accepted SOURCE dates, never compatibility logical
		// years. Unknown unrelated promises cannot erase a known absent/zero
		// bonus; honor-pollution is not source REQUEST_REDUCE_POLLUTION.
		if raw, present := policy.Scalar("FollowThroughTrustBonus"); present {
			delta, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return err
			}
			if delta != 0 {
				count, complete, err := nativeDiplomaticFollowThroughBonuses(candidate, runtime, ref.Actor, peer.PlayerID, clock.PlayerRound())
				if err != nil {
					return err
				}
				if peer.TrustComplete {
					for n := 0; n < count; n++ {
						if err := bonus("FollowThroughTrustBonus"); err != nil {
							return err
						}
					}
				}
				if !complete {
					peer.TrustComplete = false
				}
			}
		}
		war := playersAtWar(candidate, ref.Actor, peer.PlayerID)
		if !war && !NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "military-pact") && !NativeDiplomaticPactActive(candidate, ref.Actor, peer.PlayerID, "alliance") {
			positive, err := hasNativeObservedIncursion(ctx, candidate, runtime, ref.Actor, peer.PlayerID, visible)
			if err != nil {
				return err
			}
			if positive {
				stamp := int64(clock.PlayerRound())
				peer.LastIncursion = &stamp
			}
		}
	}
	if err := updateNativeDiplomaticWarDesires(ctx, candidate, row, analysis, warClock, traits, runtime.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion); err != nil {
		return err
	}
	row.Core.CacheGeneration++
	row.Core.Phase = string(NativeSourceCallbackDiplomatAttributes)
	row.Turn = ref.FrameTurn
	row.Invocation = ref.ParticipantInvocation
	copied := ref
	row.LastCallback = &copied
	if err := ctx.Err(); err != nil {
		return err
	}
	s.NativeDiplomacy = candidate.NativeDiplomacy
	return nil
}
