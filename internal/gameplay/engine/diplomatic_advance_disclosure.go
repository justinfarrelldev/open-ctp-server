package engine

import "fmt"

const NativeDirectedAdvanceDisclosureVersion = "ctp2-source-directed-advance-disclosure-v1"

// A current directed SOURCE reference, not a certificate/hash or full foreign
// research roster. Final ordinary actions must validate it in their locked trial
// and still apply all ordinary costs, target eligibility and outcome policy.
type NativeDirectedAdvanceDisclosure struct {
	Version             string `json:"version"`
	GameID              int64  `json:"game_id"`
	RulesHash           string `json:"rules_hash"`
	CatalogHash         string `json:"catalog_hash"`
	ProviderID          string `json:"provider_id"`
	RecipientID         string `json:"recipient_id"`
	AdvanceID           string `json:"advance_id"`
	ProposalID          string `json:"proposal_id"`
	Generation          uint64 `json:"generation"`
	ProposalCreatedTurn int    `json:"proposal_created_turn"`
	ValidatedTurn       int    `json:"validated_turn"`
	SourceStage         string `json:"source_stage"`
	TermIndex           int    `json:"term_index"`
}

func (r *NativeDirectedAdvanceDisclosure) UnmarshalJSON(raw []byte) error {
	type plain NativeDirectedAdvanceDisclosure
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*r = NativeDirectedAdvanceDisclosure(v)
	return nil
}
func nativeDirectedAdvanceDisclosures(s State, viewer string) []NativeDirectedAdvanceDisclosure {
	refs := []NativeDirectedAdvanceDisclosure{}
	p := s.DiplomaticProtocol
	if p == nil {
		return refs
	}
	for _, d := range p.Directions {
		if d.FromPlayerID != viewer && d.ToPlayerID != viewer || d.Latest == nil {
			continue
		}
		n := d.Latest
		proposal := n.Proposal
		terms := []DiplomaticTerm{proposal.FirstTerm()}
		if proposal.Counter != nil {
			terms = append(terms, proposal.Counter.Second)
		}
		for index, term := range terms {
			if !nativeAdvanceTerm(term.Kind) {
				continue
			}
			provider, recipient := nativeTermTransferParties(proposal, term)
			if recipient != viewer || provider == viewer {
				continue
			}
			// Only the original FIRST offer was authored by its provider at actual send.
			// A receiver-authored SECOND offer is not proof of the original sender's tech.
			providerAuthoredOffer := index == 0 && term.Kind == "offer-give-advance"
			turn := proposal.CreatedTurn
			if !providerAuthoredOffer {
				if n.Stage != diplomaticAccepted && n.Stage != diplomaticThreatAccepted || n.ResolvedTurn == nil || index == 1 && n.Stage == diplomaticThreatAccepted {
					continue
				}
				turn = *n.ResolvedTurn
			}
			refs = append(refs, NativeDirectedAdvanceDisclosure{Version: NativeDirectedAdvanceDisclosureVersion, GameID: p.GameID, RulesHash: p.RulesHash, CatalogHash: p.CatalogHash, ProviderID: provider, RecipientID: recipient, AdvanceID: term.AdvanceID, ProposalID: proposal.ID, Generation: proposal.ProtocolGeneration, ProposalCreatedTurn: proposal.CreatedTurn, ValidatedTurn: turn, SourceStage: n.Stage, TermIndex: index})
		}
	}
	return refs
}
func ValidateNativeDirectedAdvanceDisclosure(s State, viewer string, ref NativeDirectedAdvanceDisclosure) error {
	if s.DiplomaticProtocol == nil || ref.Version != NativeDirectedAdvanceDisclosureVersion || viewer == "" || ref.RecipientID != viewer || ref.ProviderID == viewer {
		return fmt.Errorf("directed advance disclosure unavailable/foreign")
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return err
	}
	provider, fromKnown := playerByIDValue(s, ref.ProviderID)
	recipient, toKnown := playerByIDValue(s, viewer)
	if !fromKnown || !toKnown || provider.Lifecycle != PlayerActive || recipient.Lifecycle != PlayerActive {
		return fmt.Errorf("directed advance disclosure participant unavailable")
	}
	for _, actual := range nativeDirectedAdvanceDisclosures(s, viewer) {
		if actual == ref {
			return nil
		}
	}
	return fmt.Errorf("directed advance source reference retired/rebound")
}
