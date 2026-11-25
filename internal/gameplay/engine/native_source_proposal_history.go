package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Bound persisted receipts independently of the live proposal. Source recipe
// cooldowns admit far fewer generations over a normal game.
const nativeSourceOffersPerDirectionLimit = 128

type nativeSourceOfferTerms struct {
	AdvanceID  string `json:"advance_id,omitempty"`
	Pollution  int    `json:"pollution,omitempty"`
	Gold       int    `json:"gold,omitempty"`
	Kind       string `json:"kind"`
	SecondKind string `json:"second_kind,omitempty"`
}

var (
	nativeEndEmbargoTerms = nativeSourceOfferTerms{Kind: "request-end-embargo"}
	nativePeaceTerms      = nativeSourceOfferTerms{Kind: "peace"}
	nativeMapTerms        = nativeSourceOfferTerms{Kind: "request-map", SecondKind: "offer-map"}
)

func (t *nativeSourceOfferTerms) UnmarshalJSON(raw []byte) error {
	type plain nativeSourceOfferTerms
	return decodeNativeGenesisObject(raw, (*plain)(t))
}

func (t nativeSourceOfferTerms) valid() bool {
	if t.AdvanceID != "" {
		return (nativeAdvanceTerm(t.Kind) || isResearchStopKind(t.Kind)) && len(t.AdvanceID) <= 512 && t.SecondKind == "" && t.Gold == 0 && t.Pollution == 0
	}
	if t.Pollution != 0 {
		return (t.Kind == "pollution-pact" || t.Kind == "request-reduce-pollution" || t.Kind == "request-honor-pollution-agreement") && t.SecondKind == "" && t.Gold == 0 && t.Pollution > 0 && t.Pollution <= math.MaxInt32
	}
	if nativeGoldTerm(t.Kind) {
		return t.Gold > 0 && t.Gold <= math.MaxInt32 && t.SecondKind == ""
	}
	if t.SecondKind == "" && t.Gold == 0 {
		switch t.Kind {
		case "ceasefire", "trade", "research-pact", "alliance", "military-pact", "request-withdraw-troops", "request-stop-piracy":
			return true
		}
	}
	return t == nativeEndEmbargoTerms || t == nativePeaceTerms || t == nativeMapTerms
}

func (t nativeSourceOfferTerms) matchesArgument(arg *DiplomaticTermArgument) bool {
	if t.Pollution != 0 {
		return arg != nil && arg.Pollution != nil && nativeArgumentCount(arg) == 1 && *arg.Pollution == t.Pollution
	}
	if t.Gold == 0 {
		return arg == nil
	}
	return arg != nil && arg.Gold != nil && nativeArgumentCount(arg) == 1 && *arg.Gold == t.Gold
}
func (t nativeSourceOfferTerms) matches(p DiplomaticProposal) bool {
	if !t.valid() || p.Kind != t.Kind || !t.matchesArgument(p.Argument) || p.AdvanceID != t.AdvanceID {
		return false
	}
	if t.SecondKind == "" {
		return p.InitialSecond == nil
	}
	return p.InitialSecond != nil && p.InitialSecond.Kind == t.SecondKind && p.InitialSecond.Argument == nil && p.InitialSecond.AdvanceID == ""
}

// Published only by Continue after the exact ordinary terminal result, never
// consulted to admit a response. Begin resets the traversal, not this lineage.
type nativeSourceOfferReceipt struct {
	ProposalID string                        `json:"proposal_id"`
	Generation uint64                        `json:"generation"`
	Terms      nativeSourceOfferTerms        `json:"terms"`
	Stage      string                        `json:"stage"`
	Continued  NativeSourceCallbackReference `json:"continued"`
}

func (o *nativeSourceOfferReceipt) UnmarshalJSON(raw []byte) error {
	type plain nativeSourceOfferReceipt
	return decodeNativeGenesisObject(raw, (*plain)(o))
}

func (o nativeSourceOfferReceipt) matches(n *DiplomaticNegotiation) bool {
	return n != nil && n.Proposal.ID == o.ProposalID && n.Proposal.ProtocolGeneration == o.Generation && n.Proposal.FromPlayerID == o.Continued.Actor && n.Proposal.ToPlayerID == o.Continued.SubjectID && n.Proposal.CreatedTurn == o.Continued.FrameTurn && o.Terms.matches(n.Proposal) && n.Stage == o.Stage &&
		(nativeOfferAccepted(n, o.Continued.SubjectID, o.Continued.FrameTurn) || nativeSenderRejected(n, o.Continued.Actor, o.Continued.FrameTurn) || nativeChangedNegotiationTerminal(n, o.Continued.FrameTurn))
}

// Legacy End Embargo had an implicit first generation and no stored stage.
// Its stage can only be recovered while the same exact generation is current.
func nativeLegacyEndEmbargoReceipt(s State, row NativeDiplomaticParticipant) (nativeSourceOfferReceipt, bool) {
	ref := row.EndEmbargoOutcome
	if ref == nil || s.DiplomaticProtocol == nil {
		return nativeSourceOfferReceipt{}, false
	}
	receiver, known := playerByIDValue(s, ref.SubjectID)
	if !known || receiver.Controller != ControllerHuman {
		return nativeSourceOfferReceipt{}, false // AI receipts always have explicit directional lineage.
	}
	d := nativeDirection(s.DiplomaticProtocol, row.PlayerID, ref.SubjectID, false)
	if d == nil || d.Latest == nil {
		return nativeSourceOfferReceipt{}, false
	}
	o := nativeSourceOfferReceipt{ProposalID: d.Latest.Proposal.ID, Generation: 1, Terms: nativeEndEmbargoTerms, Stage: d.Latest.Stage, Continued: *ref}
	n := nativeIssuedNegotiation(s, row.PlayerID, ref.SubjectID, o.ProposalID, o.Generation, o.Terms)
	return o, o.matches(n)
}

func nativeSourceReceiptFor(row NativeDiplomaticParticipant, id string) *nativeSourceOfferReceipt {
	for i := range row.SourceOfferHistory {
		if row.SourceOfferHistory[i].ProposalID == id {
			return &row.SourceOfferHistory[i]
		}
	}
	return nil
}

// This read is stricter than history retention: any unknown outgoing birth,
// non-source supersession, threat, or pending offer invalidates recipe facts.
func nativeSourceOfferPrefix(s State, actor, peer string) ([]nativeSourceOfferReceipt, bool) {
	if s.DiplomaticProtocol == nil {
		return nil, false
	}
	d := nativeDirection(s.DiplomaticProtocol, actor, peer, false)
	prefix, known := nativeSourceTerminalOfferReceipts(s, actor, peer)
	if !known {
		return nil, false
	}
	if d == nil {
		return nil, len(prefix) == 0
	}
	if d.Generation != uint64(len(prefix)) {
		return nil, false
	}
	if len(prefix) == 0 {
		return nil, d.Latest == nil
	}
	return prefix, prefix[len(prefix)-1].matches(d.Latest)
}

// Retired generations, before matching them to a terminal or pending Latest.
func nativeSourceTerminalOfferReceipts(s State, actor, peer string) ([]nativeSourceOfferReceipt, bool) {
	row := nativeDiplomaticParticipantFor(&s, actor)
	if row == nil {
		return nil, false
	}
	var prefix []nativeSourceOfferReceipt
	for _, o := range row.SourceOfferHistory {
		if o.Continued.SubjectID == peer {
			if o.Generation != uint64(len(prefix))+1 {
				return nil, false
			}
			prefix = append(prefix, o)
		}
	}
	if len(prefix) == 0 && row.EndEmbargoOutcome != nil && row.EndEmbargoOutcome.SubjectID == peer {
		if o, ok := nativeLegacyEndEmbargoReceipt(s, *row); ok {
			prefix = append(prefix, o)
		} else {
			return nil, false
		}
	}
	return prefix, true
}

func nativeSourceIncomingHistoryKnown(s State, actor, peer string) bool {
	if s.DiplomaticProtocol == nil {
		return false
	}
	d := nativeDirection(s.DiplomaticProtocol, peer, actor, false)
	if d == nil {
		return true
	}
	if len(d.ActiveThreats) != 0 || len(d.Threats) != 0 {
		return false
	}
	if d.Generation == 0 {
		return d.Latest == nil
	}
	if d.Generation != 1 || d.Latest == nil {
		return false
	}
	p := d.Latest.Proposal
	return p.FromPlayerID == peer && p.ToPlayerID == actor && p.ProtocolGeneration == d.Generation &&
		nativePeaceTerms.matches(p) && d.Latest.ResolvedTurn != nil && nativeOfferAccepted(d.Latest, actor, *d.Latest.ResolvedTurn)
}

// Only acceptance starts an agreement. Rejected attempt timestamps are used
// separately by Foreigner's proposal timeout. A future accepted round is invalid.
func nativeSourceAcceptedRecipeAge(history []nativeSourceOfferReceipt, peer string, terms nativeSourceOfferTerms, round int64) *int64 {
	age := int64(-1)
	for i := len(history) - 1; i >= 0; i-- {
		o := history[i]
		if (peer == "" || o.Continued.SubjectID == peer) && o.Terms == terms && (o.Stage == diplomaticAccepted || o.Stage == diplomaticThreatAccepted) {
			age = round - int64(o.Continued.PlayerRound)
			if age < 0 {
				return nil
			}
			break
		}
	}
	return &age
}

func nativeSourceProposalTimedOut(prefix []nativeSourceOfferReceipt, terms nativeSourceOfferTerms, round, window int64) diplomacy.DiplomaticDecision {
	// The only supported incoming history is ordinary (not source AI) Peace.
	// For outgoing attempts, only the newest matching terminal round counts.
	for i := len(prefix) - 1; i >= 0; i-- {
		o := prefix[i]
		if o.Terms == terms {
			then := int64(o.Continued.PlayerRound)
			if then > round {
				return diplomacy.DiplomaticDecision{}
			}
			return diplomacy.DiplomaticKnown(round-then <= window)
		}
	}
	return diplomacy.DiplomaticKnown(false)
}

func validateNativeSourceOfferHistory(s State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, r *rules.RuntimeRules) error {
	if len(row.SourceOfferHistory) == 0 {
		return nil
	}
	if len(row.SourceOfferHistory) > nativeSourceOffersPerDirectionLimit*(rules.OriginalMaxPlayers-1) {
		return fmt.Errorf("source offer history exceeds its roster bound")
	}
	last := map[string]uint64{}
	hasEndEmbargo := false
	var previous NativeSourceCallbackReference
	for _, o := range row.SourceOfferHistory {
		ref := o.Continued
		if err := validateNativeSourceOfferContinuation(s, row, cursor, r, ref); err != nil {
			return err
		}
		from, fromKnown := playerByIDValue(s, ref.Actor)
		to, toKnown := playerByIDValue(s, ref.SubjectID)
		if !fromKnown || !toKnown || from.NativeIndex == nil || to.NativeIndex == nil || from.Controller != ControllerAI || !nativeSourceRecipientSupportsTerms(to, o.Terms) || s.DiplomaticProtocol == nil {
			return fmt.Errorf("invalid retired source offer parties")
		}
		id, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, o.Generation)
		if err != nil || o.ProposalID != id || !o.Terms.valid() || o.Generation != last[to.ID]+1 || o.Generation > nativeSourceOffersPerDirectionLimit || (o.Stage != diplomaticAccepted && o.Stage != diplomaticSenderRejected && o.Stage != diplomaticThreatAccepted && o.Stage != diplomaticThreatRejected) ||
			ref.EventSerial <= previous.EventSerial || ref.FrameGeneration <= previous.FrameGeneration || ref.ParticipantInvocation < previous.ParticipantInvocation || ref.PlayerRound < previous.PlayerRound || ref.FrameTurn < previous.FrameTurn ||
			ref.ParticipantInvocation == previous.ParticipantInvocation && (ref.PlayerRound != previous.PlayerRound || ref.FrameTurn != previous.FrameTurn) {
			return fmt.Errorf("invalid retired source offer lineage")
		}
		if o.Terms == nativeEndEmbargoTerms && !hasEndEmbargo {
			if row.EndEmbargoOutcome == nil || *row.EndEmbargoOutcome != ref {
				return fmt.Errorf("first retired End Embargo differs from its original outcome")
			}
			hasEndEmbargo = true
		}
		if o.Terms == nativeMapTerms && (r.NativeMapSharingVersion != rules.NativeMapSharingVersion || r.NativeInitialCompoundVersion != rules.NativeInitialCompoundVersion || !diplomaticV3(&s)) {
			return fmt.Errorf("retired map offer has no pinned compound capability")
		}
		d := nativeDirection(s.DiplomaticProtocol, from.ID, to.ID, false)
		if d == nil || d.Generation < o.Generation || (d.Generation == o.Generation && !o.matches(d.Latest)) {
			return fmt.Errorf("source offer history disagrees with ordinary directional birth")
		}
		if n := row.Negotiations; n != nil && n.Callback.ParticipantInvocation == ref.ParticipantInvocation {
			cycle := nativeProposalCycleByOffer(n, o.ProposalID)
			if cycle == nil || cycle.PeerID != to.ID || cycle.Offer.Continued == nil || *cycle.Offer.Continued != ref || cycle.Offer.generation() != o.Generation || cycle.Offer.terms() != o.Terms || cycle.Offer.Rejection != nil && o.Stage != diplomaticSenderRejected {
				return fmt.Errorf("source offer receipt differs from live traversal")
			}
		}
		last[to.ID], previous = o.Generation, ref
	}
	return nil
}

func validateNativeOfferCycleLineage(row NativeDiplomaticParticipant, n *NativeSourceNegotiations, c NativeNegotiationCycle) error {
	o := c.Offer
	var prior uint64
	for _, receipt := range row.SourceOfferHistory {
		if receipt.Continued.SubjectID != c.PeerID || receipt.Generation >= o.generation() {
			continue
		}
		ref := receipt.Continued
		if ref.ParticipantInvocation > n.Callback.ParticipantInvocation || ref.EventSerial >= c.ReactionSerial || ref.FrameGeneration >= c.ReactionResult.FrameGeneration || ref.PlayerRound > n.Callback.PlayerRound {
			return fmt.Errorf("source offer supersedes an ineligible prior recipe")
		}
		prior++
	}
	if o.generation() != prior+1 {
		return fmt.Errorf("source offer lost its prior directional generations")
	}
	receipt := nativeSourceReceiptFor(row, o.ProposalID)
	if o.Continued == nil {
		if receipt == nil {
			return nil
		}
	} else if o.Terms == nil && o.Generation == 0 && row.EndEmbargoOutcome != nil && *row.EndEmbargoOutcome == *o.Continued {
		return nil // separately checked as legacy End Embargo
	} else if receipt != nil && receipt.Continued == *o.Continued && receipt.Generation == o.generation() && receipt.Terms == o.terms() {
		return nil
	}
	return fmt.Errorf("source offer continuation differs from its retained lineage")
}
