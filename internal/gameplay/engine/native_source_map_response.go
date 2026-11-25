package engine

import (
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceMapOfferSupported(s State, r *rules.RuntimeRules, sender, receiver string) bool {
	return r != nil && r.NativeMapSharingVersion == rules.NativeMapSharingVersion && r.NativeInitialCompoundVersion == rules.NativeInitialCompoundVersion &&
		diplomaticV3(&s) && nativeMapRecipient(&s, sender) != nil && nativeMapRecipient(&s, receiver) != nil
}

func nativeSourceMapReply(s State, n *NativeSourceNegotiations, cycle *NativeNegotiationCycle, r *rules.RuntimeRules, program *rules.OriginalAIProgram) (accept, known bool) {
	sender, receiver := n.Callback.Actor, cycle.PeerID
	if n.Callback.PlayerRound < 1 || !nativeSourceMapOfferSupported(s, r, sender, receiver) {
		return false, false
	}
	const request, offer = "PROPOSAL_REQUEST_MAP", "PROPOSAL_OFFER_MAP"
	for _, pair := range [][2]string{{request, offer}, {offer, request}} {
		if !nativeMapProposalHasUnconditionalPriority(program, pair[0]) {
			return false, false // The reviewed pair is Request + Gift, not a treaty or a simple gift.
		}
		record, _ := program.Record("DiplomacyProposal", pair[0])
		if len(record.Record.FieldsByKey("Reciprocal")) != 1 || record.Record.FirstValue("Reciprocal") != pair[1] {
			return false, false
		}
	}
	row := nativeDiplomaticParticipantFor(&s, receiver)
	if row == nil {
		return false, false
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, sender)
	if peer == nil {
		return false, false
	}
	a, b, known := nativeSourceProposalResponsePriorities(program, peer.PolicyID, request)
	if !known {
		return false, false
	}
	return nativeSourceMapResponseWinner(a, b, nativeSourceGiveMapSpecialist(s, n, cycle, *peer, r, program))
}

// GiveMap precedes generic Reject then Accept. For an exact argument-free
// request-map + offer-map, ConsiderCounterResponse sees the very same SECOND
// type and default DiplomacyArg, so its ordinary result is Accept, not Counter.
func nativeSourceGiveMapSpecialist(s State, n *NativeSourceNegotiations, cycle *NativeNegotiationCycle, peer diplomacy.ParticipantPeer, r *rules.RuntimeRules, program *rules.OriginalAIProgram) diplomacy.DiplomaticDecision {
	sender, receiver, round := n.Callback.Actor, cycle.PeerID, n.Callback.PlayerRound
	for _, pact := range []string{"alliance", "trade", "military-pact"} {
		if NativeDiplomaticPactActive(s, sender, receiver, pact) {
			return diplomacy.DiplomaticKnown(true)
		}
	}
	if playersAtWar(s, sender, receiver) { // AgreementMatrix::TurnsSinceLastWar returns zero.
		return diplomacy.DiplomaticKnown(false)
	}
	if peer.RegardComplete && nativeSourcePeacefulPublicRegard(s, receiver, sender, peer.Regard.Total) <= diplomacy.DiplomaticColdwarRegard {
		return diplomacy.DiplomaticKnown(false)
	}
	history := s.NativeDiplomacy.Wars
	at := nativeWarPairIndex(history, sender, receiver)
	if at < 0 || validateNativeDiplomaticWars(s, r) != nil {
		return diplomacy.DiplomaticDecision{}
	}
	peace, _, err := nativeSourceWarDurationsAtRound(history.Pairs[at].Last, round, false)
	if err != nil {
		return diplomacy.DiplomaticDecision{}
	}
	if peace >= 0 && peace < 5 {
		return diplomacy.DiplomaticKnown(false)
	}
	if !peer.RegardComplete {
		return diplomacy.DiplomaticDecision{}
	}
	age := nativeSourceMapReplyAgreementAge(s, n, cycle)
	if age == nil || *age > math.MaxInt16 { // AgreementMatrix's duration is signed16.
		return diplomacy.DiplomaticDecision{}
	}
	if *age == -1 {
		return diplomacy.DiplomaticKnown(true)
	}
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return diplomacy.DiplomaticDecision{}
	}
	raw, _ := policy.Scalar("WantMapTurns")
	want, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || *age < want {
		// The recently seen Map path compares proposal profit with the receiver's
		// own source treasury and science-pool bounds. It is not joined here.
		return diplomacy.DiplomaticDecision{}
	}
	return diplomacy.DiplomaticKnown(true)
}

func nativeSourceMapResponseWinner(accept, reject int64, specialist diplomacy.DiplomaticDecision) (bool, bool) {
	priority, yes := max(int64(10), reject), false
	if accept > 0 && priority < 50 {
		priority, yes = 50, true
	}
	known := specialist.Known && !specialist.Estimated
	if accept <= 10 || accept < priority || known && !specialist.Value {
		return yes, priority > 10 // The advisory Reject(10) does not authorize a response.
	}
	if yes || known && specialist.Value {
		return true, true
	}
	return false, false
}

// AgreementMatrix writes a REQUEST_MAP slot for both parties in an accepted
// exchange. This slice admits the same reverse history as the sender: no
// offer, or exactly one ordinary accepted Peace, neither of which adds Map.
func nativeSourceMapReplyAgreementAge(s State, n *NativeSourceNegotiations, cycle *NativeNegotiationCycle) *int64 {
	sender, receiver := n.Callback.Actor, cycle.PeerID
	if !nativeSourceIncomingHistoryKnown(s, sender, receiver) {
		return nil
	}
	incoming, known := nativeSourceTerminalOfferReceipts(s, sender, receiver)
	if !known || uint64(len(incoming))+1 != cycle.Offer.generation() ||
		validateNativeOfferCycleLineage(*nativeDiplomaticParticipantFor(&s, sender), n, *cycle) != nil {
		return nil // The sole extra generation must be the exact Shown window.
	}
	return nativeSourceAcceptedRecipeAge(incoming, receiver, nativeMapTerms, int64(n.Callback.PlayerRound))
}
