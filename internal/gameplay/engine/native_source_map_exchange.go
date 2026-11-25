package engine

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Derive MAKE_FRIEND recipe inputs from the actual sender and pinned policy.
// The source candidate and its missing data are not a transport capability.
func populateNativeMapExchangeFacts(ctx context.Context, s State, actor string, peer diplomacy.ParticipantPeer, r *rules.RuntimeRules, program *rules.OriginalAIProgram, facts *diplomacy.OriginalProposalAvailabilityFacts) error {
	if r.NativeMapSharingVersion != rules.NativeMapSharingVersion || r.NativeInitialCompoundVersion != rules.NativeInitialCompoundVersion {
		return nil
	}
	m := &diplomacy.OriginalMapExchangeFacts{}
	facts.MapExchange = m
	if peer.TrustComplete {
		m.TrustAtLeastNeutral = diplomacy.DiplomaticKnown(peer.Trust >= diplomacy.DiplomaticNeutralRegard)
	}
	peace := NativeDiplomaticPactActive(s, actor, peer.PlayerID, "peace")
	if peer.RegardComplete && facts.AtWar.Known && !facts.AtWar.Estimated && !facts.AtWar.Value {
		public := nativeSourcePeacefulPublicRegard(s, actor, peer.PlayerID, peer.Regard.Total)
		m.PublicAboveColdwar = diplomacy.DiplomaticKnown(public > diplomacy.DiplomaticColdwarRegard)
		facts.EffectiveNeutral = diplomacy.DiplomaticKnown(peer.Regard.Effective > diplomacy.DiplomaticColdwarRegard)
	}
	facts.SendPriorities = map[string]*int64{}
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return err
	}
	embassy, err := nativeSourceHasEmbassyWith(ctx, s, actor, peer.PlayerID, r)
	if err != nil && !errors.Is(err, errNativeWonderEffectUnavailable) {
		return err
	}
	noEmbassy := err == nil && !embassy
	for _, term := range []struct{ source, pact string }{
		{"PROPOSAL_TREATY_PEACE", "peace"}, {"PROPOSAL_TREATY_RESEARCH_PACT", "research-pact"}, {"PROPOSAL_TREATY_ALLIANCE", "alliance"},
	} {
		_, bound := nativeSourceProposalElement(program, policy, term.source)
		record, ok := program.Record("DiplomacyProposal", term.source)
		if !bound || !ok || record.Record.FirstValue("Class") != "Treaty" {
			continue
		}
		if NativeDiplomaticPactActive(s, actor, peer.PlayerID, term.pact) ||
			noEmbassy && len(record.Record.FieldsByKey("HasEmbassy")) == 1 ||
			!peace && len(record.Record.FieldsByKey("HasPeaceTreaty")) == 1 {
			// Independent InvalidNewProposal predicates prove a -1 getter,
			// regardless of the private science/relative-strength operands.
			value := int64(-1)
			facts.SendPriorities[term.source] = &value
		}
	}
	if raw, present := policy.Scalar("WantMapTurns"); present {
		value, err := strconv.ParseInt(raw, 10, 16) // GetNewProposalTimeout takes sint16.
		if err != nil {
			return fmt.Errorf("invalid pinned WantMapTurns: %w", err)
		}
		m.WantMapTurns = &value
	}
	prefix, known := nativeSourceOfferPrefix(s, actor, peer.PlayerID)
	if !known || !nativeSourceIncomingHistoryKnown(s, actor, peer.PlayerID) {
		return nil
	}
	clock, err := CurrentNativeSourceClock(s)
	if err != nil {
		return err
	}
	round := int64(clock.PlayerRound())
	m.RequestDuration = nativeSourceMapRequestDuration(prefix, round)
	if m.WantMapTurns != nil {
		m.TimedOut = nativeSourceProposalTimedOut(prefix, nativeMapTerms, round, *m.WantMapTurns)
	}
	const peaceRecord = "PROPOSAL_TREATY_PEACE"
	if facts.SendPriorities[peaceRecord] == nil && !facts.AtWar.Value && nativePeaceProposalRecordSupported(program) {
		facts.SendPriorities[peaceRecord], err = nativePolicySendPriority(program, policy, peaceRecord)
		if err != nil {
			return err
		}
	}
	for _, id := range []string{"PROPOSAL_REQUEST_MAP", "PROPOSAL_OFFER_MAP"} {
		if !nativeMapProposalHasUnconditionalPriority(program, id) {
			continue
		}
		priority, err := nativePolicySendPriority(program, policy, id)
		if err != nil {
			return err
		}
		facts.SendPriorities[id] = priority
	}
	return nil
}

// The nonwar, nonneutral branch of Diplomat::GetPublicRegard. The caller
// proves those predicates and complete own public regard before use.
func nativeSourcePeacefulPublicRegard(s State, actor, peer string, total int64) int64 {
	if total <= diplomacy.DiplomaticHotwarRegard && NativeDiplomaticPactActive(s, actor, peer, "peace") {
		return diplomacy.DiplomaticHotwarRegard + 1
	}
	if total <= diplomacy.DiplomaticColdwarRegard && (NativeDiplomaticPactActive(s, actor, peer, "alliance") ||
		NativeDiplomaticPactActive(s, actor, peer, "research-pact") || NativeDiplomaticPactActive(s, actor, peer, "military-pact")) {
		return diplomacy.DiplomaticColdwarRegard + 1
	}
	return total
}

// Agreement duration is independent of the last negotiation outcome: a
// rejection starts no agreement, and expiry of a unit grant ends no agreement.
func nativeSourceMapRequestDuration(prefix []nativeSourceOfferReceipt, round int64) *int64 {
	return nativeSourceAcceptedRecipeAge(prefix, "", nativeMapTerms, round)
}

// The actual MakePeace attempt uses its selected-player clock. An old pin or
// undisclosed effect leaves coldwar unknown, not a copied hotwar stamp.
func populateNativePeaceFacts(s State, row NativeDiplomaticParticipant, peer diplomacy.ParticipantPeer, facts *diplomacy.OriginalProposalAvailabilityFacts) error {
	clock, err := CurrentNativeSourceClock(s)
	if err != nil {
		return err
	}
	round := int64(clock.PlayerRound())
	p := &diplomacy.OriginalPeaceProposalFacts{HotwarAge: nativeSourceLastHotwarAttackAge(s, row, peer.PlayerID), ColdwarAge: nativeSourceLastColdwarAttackAge(s, row, peer.PlayerID, clock.PlayerRound()), LastIncursion: peer.LastIncursion, Round: &round}
	if peer.TrustComplete {
		trust := peer.Trust
		p.Trust = &trust
	}
	if prefix, known := nativeSourceOfferPrefix(s, row.PlayerID, peer.PlayerID); known && nativeSourceIncomingHistoryKnown(s, row.PlayerID, peer.PlayerID) {
		p.TimedOut = nativeSourceProposalTimedOut(prefix, nativePeaceTerms, round, 25)
	}
	facts.Peace = p
	return nil
}

func nativePeaceProposalRecordSupported(program *rules.OriginalAIProgram) bool {
	record, known := program.Record("DiplomacyProposal", "PROPOSAL_TREATY_PEACE")
	if !known || record.Record.FirstValue("Type") != "TREATY_PEACE" || record.Record.FirstValue("Category") != "Treaty" || record.Record.FirstValue("Class") != "Treaty" || len(record.Record.FieldsByKey("NoHotwar")) != 1 {
		return false
	}
	for _, field := range record.Record.Fields {
		if !nativeSourceProposalDisplayField(field.Key) && field.Key != "NoHotwar" && field.Key != "TrustViolationGlobal" {
			return false
		}
	}
	return true
}

func nativeSourceProposalDisplayField(key string) bool {
	switch key {
	case "Type", "Title", "Category", "Class", "Excludes", "Reciprocal", "Image", "ImageSlot", "Details0", "Details1", "Details2", "Details3", "Details4", "DetailsEx0", "DetailsEx1", "DetailsEx2", "DetailsEx3", "DetailsEx4":
		return true
	default:
		return false
	}
}

func nativeMapProposalHasUnconditionalPriority(program *rules.OriginalAIProgram, id string) bool {
	record, ok := program.Record("DiplomacyProposal", id)
	if !ok || record.Record.FirstValue("Type") != id[len("PROPOSAL_"):] || len(record.Record.FieldsByKey("Arg1")) != 0 {
		return false
	}
	// Treat the actual reviewed metadata as an allowlist. Unknown guards in a
	// mod cannot get the released unconditional getter semantics for free.
	for _, field := range record.Record.Fields {
		if !nativeSourceProposalDisplayField(field.Key) {
			return false
		}
	}
	if id == "PROPOSAL_REQUEST_MAP" {
		return record.Record.FirstValue("Class") == "Request" && record.Record.FirstValue("Category") == "Request"
	}
	return id == "PROPOSAL_OFFER_MAP" && record.Record.FirstValue("Class") == "Offer" && record.Record.FirstValue("Category") == "Gift"
}

// CtpAi initializes the native type-to-element index from the first matching
// Type in DEFAULT, and GetNewProposalPriority applies that index to the active
// policy. Refuse remapped/missing slots instead of looking up a convenient name
// elsewhere in the active record (or reproducing the source's index-0 fallback).
func nativeSourceProposalElement(program *rules.OriginalAIProgram, policy *rules.OriginalAIEffectiveRecord, id string) (rules.RetailRawField, bool) {
	var zero rules.RetailRawField
	kind, prefixed := strings.CutPrefix(id, "PROPOSAL_")
	record, known := program.Record("DiplomacyProposal", id)
	if !prefixed || !known || record.Record.FirstValue("Type") != kind {
		return zero, false
	}
	base, err := program.Diplomacy("DIPLOMACY_DEFAULT")
	if err != nil {
		return zero, false
	}
	for i, elem := range base.Elements("ProposalElement") {
		name := elem.FirstValue("Proposal")
		ref, known := program.Record("DiplomacyProposal", name)
		if !known {
			return zero, false
		}
		if ref.Record.FirstValue("Type") != kind {
			continue
		}
		active := policy.Elements("ProposalElement")
		if name != id || i >= len(active) || active[i].FirstValue("Proposal") != id {
			return zero, false
		}
		return active[i], true
	}
	return zero, false
}

func nativePolicySendPriority(program *rules.OriginalAIProgram, policy *rules.OriginalAIEffectiveRecord, id string) (*int64, error) {
	elem, bound := nativeSourceProposalElement(program, policy, id)
	if !bound {
		return nil, nil
	}
	value := int64(-1)
	if raw := elem.FirstValue("SendPriority"); raw != "" {
		var err error
		value, err = strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, err
		}
	}
	return &value, nil
}
