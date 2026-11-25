package engine

import (
	"context"
	"errors"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeFairOfferMotivation(kind string, m diplomacy.DiplomaticMotivationKind) bool {
	switch kind {
	case "request-withdraw-troops":
		return true // independent Reaction PRE, including the end iterator
	case "request-stop-piracy":
		return m == diplomacy.MotivationFearPiracy
	case "request-give-gold":
		return m == diplomacy.MotivationDesireGold || m == diplomacy.MotivationDesireAttack || m == diplomacy.MotivationFearPiracy
	case "request-end-embargo":
		return m == diplomacy.MotivationDesireGold
	case "ceasefire":
		return m == diplomacy.MotivationFearCityDefense || m == diplomacy.MotivationFearMilitaryRank
	case "peace", "request-map", "research-pact", "trade", "alliance":
		return m == diplomacy.MotivationDesireMakeFriend
	case "request-give-advance", "request-stop-research":
		return m == diplomacy.MotivationFearScienceRank
	case "offer-give-advance", "offer-give-gold":
		return m == diplomacy.MotivationDesireEnlistFriend
	case "pollution-pact", "request-reduce-pollution", "request-honor-pollution-agreement":
		return m == diplomacy.MotivationFearPollution
	case "military-pact":
		return m == diplomacy.MotivationDesireEnlistFriend
	}
	return false
}

// Start with the actual considered source proposals. On the fair profile an
// unobservable competitor is not a veto. Additional choices use the observer's
// own policy weights and memories, in a stable order (first wins ties).
func nativeFairOffer(ctx context.Context, s State, e NativeSourceEvent, r *rules.RuntimeRules, assessments ...diplomacy.OriginalProposalAssessment) (nativeSourceOfferTerms, error) {
	row := nativeDiplomaticParticipantFor(&s, e.Actor)
	peer := diplomacy.ParticipantPeerFor(&row.Core, e.SubjectID)
	if peer == nil {
		return nativeSourceOfferTerms{}, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nativeSourceOfferTerms{}, err
	}
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return nativeSourceOfferTerms{}, err
	}
	var best nativeSourceOfferTerms
	priority := int64(-1)
	history, known := nativeSourceOfferPrefix(s, e.Actor, e.SubjectID)
	if !known || len(history) >= nativeSourceOffersPerDirectionLimit {
		return best, nil
	}
	consider := func(t nativeSourceOfferTerms, p int64) {
		if p <= priority || p <= 0 || !t.valid() {
			return
		}
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Terms.Kind == t.Kind {
				if int64(e.PlayerRound)-int64(history[i].Continued.PlayerRound) <= 20 {
					return
				}
				break
			}
		}
		best, priority = t, p
	}
	for _, a := range assessments {
		for _, cb := range a.PreCallbacks {
			if c := cb.Candidate; c != nil && cb.Availability == diplomacy.OriginalProposalPresent && nativeSourceProposalTransportSupports(c) {
				consider(nativeSourceOfferTerms{Kind: c.Kind, SecondKind: c.SecondKind}, c.Priority)
			}
		}
	}
	var motive diplomacy.DiplomaticMotivation
	if i := int(*e.NegotiationIndex); i < len(row.BeginCaches.Motivations) {
		motive = row.BeginCaches.Motivations[i]
	}
	war := playersAtWar(s, e.Actor, e.SubjectID)
	peace := NativeDiplomaticPactActive(s, e.Actor, e.SubjectID, "peace")
	friendly := peer.RegardComplete && peer.Regard.Effective >= diplomacy.DiplomaticNeutralRegard
	nation := nationForID(&s, row.NationID)
	for _, kind := range []string{"ceasefire", "request-end-embargo", "peace", "request-map", "request-stop-piracy", "request-give-gold", "research-pact", "trade", "alliance", "military-pact", "request-withdraw-troops", "request-give-advance", "request-stop-research", "offer-give-advance", "offer-give-gold", "request-honor-pollution-agreement", "pollution-pact", "request-reduce-pollution"} {
		if !nativeFairOfferMotivation(kind, motive.Kind) || NativeDiplomaticPactActive(s, e.Actor, e.SubjectID, kind) {
			continue
		}
		t := nativeSourceOfferTerms{Kind: kind}
		record, ok := program.Record("DiplomacyProposal", nativeSourceOfferTermRecord(kind))
		if !ok || len(record.Record.FieldsByKey("Disabled")) != 0 {
			continue
		}
		has := func(flag string) bool { return len(record.Record.FieldsByKey(flag)) != 0 }
		if has("HasPeaceTreaty") && !peace || has("NoHotwar") && war {
			continue
		}
		if has("HasEmbassy") {
			embassy, err := nativeSourceHasEmbassyWith(ctx, s, e.Actor, e.SubjectID, r)
			if err != nil && !errors.Is(err, errNativeWonderEffectUnavailable) {
				return best, err
			}
			if !embassy {
				continue
			}
		}
		switch kind {
		case "request-end-embargo":
			if !nativeDiplomaticEmbargo(s, e.SubjectID, e.Actor) {
				continue
			}
		case "request-map":
			if war || !friendly || !peer.TrustComplete || peer.Trust < diplomacy.DiplomaticNeutralRegard || !nativeSourceMapOfferSupported(s, r, e.Actor, e.SubjectID) {
				continue
			}
			t = nativeMapTerms
		case "request-give-advance":
			if nation == nil {
				continue
			}
			for _, d := range nativeDirectedAdvanceDisclosures(s, e.Actor) {
				if d.ProviderID == e.SubjectID && !containsString(nation.Advances, d.AdvanceID) && (t.AdvanceID == "" || d.AdvanceID < t.AdvanceID) {
					t.AdvanceID = d.AdvanceID
				}
			}
			if t.AdvanceID == "" {
				continue
			}
		case "request-stop-research":
			if nation == nil || nation.ResearchTargetID == "" || validateResearchStopTerms(s, *r, kind, nation.ResearchTargetID) != nil {
				continue
			}
			t.AdvanceID = nation.ResearchTargetID
		case "offer-give-advance":
			if nation == nil || !friendly {
				continue
			}
			for _, id := range nation.Advances {
				if t.AdvanceID == "" || id < t.AdvanceID {
					t.AdvanceID = id
				}
			}
			if t.AdvanceID == "" {
				continue
			}
		case "offer-give-gold":
			if nation == nil || !friendly || nation.Gold < 10 {
				continue
			}
			t.Gold = nation.Gold / 10
		case "request-honor-pollution-agreement":
			level, active, err := NativePollutionPactTarget(s, e.Actor, e.SubjectID)
			if err != nil {
				return best, err
			}
			if !active || level <= 0 {
				continue
			}
			t.Pollution = level
		case "pollution-pact", "request-reduce-pollution":
			if r.PollutionDisabled || s.Pollution == nil || len(s.Pollution.History) == 0 || s.Pollution.History[0] <= 0 || s.Pollution.History[0] > math.MaxInt32 {
				continue
			}
			if kind != "pollution-pact" && s.DiplomaticProtocol.Commitments == nil {
				continue
			}
			t.Pollution = max(1, int(s.Pollution.History[0]*9/10)) // public trend, never a foreign polluter's census
		case "ceasefire":
			if !war {
				continue
			}
		case "peace":
			if war || !friendly || peer.WarDesire.Known && peer.WarDesire.Value {
				continue
			}
		case "request-stop-piracy":
			if s.DiplomaticProtocol.Commitments == nil || !nativeFairAttributedPiracy(row, peer.PlayerID, e.PlayerRound) {
				continue
			}
		case "request-give-gold":
			if war || nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
				continue
			}
			amount := int64(nation.NativeEconomy.GoldStats.IncomeThisTurn) * 2
			if motive.Kind == diplomacy.MotivationFearPiracy { // Seek reparations only from the attributed pirate, never from a guessed route owner.
				amount = 0
				if nativeFairAttributedPiracy(row, peer.PlayerID, e.PlayerRound) && nation.NativeParticipant != nil && nation.NativeParticipant.MapAnalysis != nil {
					if loss := nation.NativeParticipant.MapAnalysis.OwnPiracyLoss; loss != nil {
						amount = *loss
					}
				}
			}
			if motive.Kind == diplomacy.MotivationDesireAttack && (!peer.WarDesire.Known || !peer.WarDesire.Value) {
				continue
			}
			if amount <= 0 || amount > math.MaxInt32 {
				continue
			}
			t.Gold = int(amount)
		case "request-withdraw-troops":
			if war || s.DiplomaticProtocol.Commitments == nil || peer.LastIncursion == nil || *peer.LastIncursion != int64(e.PlayerRound) {
				continue
			}
		default:
			if !peace || war || !friendly || kind == "alliance" && (!peer.TrustComplete || peer.Trust < diplomacy.DiplomaticFriendRegard) {
				continue
			}
		}
		p, err := nativePolicySendPriority(program, policy, nativeSourceOfferTermRecord(kind))
		if err != nil {
			return best, err
		}
		if p != nil {
			consider(t, *p)
		}
	}
	return best, nil
}

func nativeFairAttributedPiracy(row *NativeDiplomaticParticipant, peer string, round int32) bool {
	if row.Piracy != nil {
		for _, event := range row.Piracy.Events {
			if event.PiratingPlayerID == peer && event.LastRound == round {
				return true
			}
		}
	}
	return false
}
