package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// EffectiveOrderedTerms preserves FIRST and the provenance of SECOND. Initial
// compounds cannot enter the unimplemented replacement/counter/threat path.
func (p DiplomaticProposal) EffectiveOrderedTerms() ([]DiplomaticTerm, error) {
	if p.InitialSecond != nil && (p.Counter != nil || p.Threat != nil) {
		return nil, fmt.Errorf("initial compound cannot combine with counter or threat")
	}
	terms := []DiplomaticTerm{p.FirstTerm()}
	if p.InitialSecond != nil {
		terms = append(terms, p.InitialSecond.Clone())
	} else if p.Counter != nil {
		terms = append(terms, p.Counter.Second.Clone())
	}
	return terms, nil
}

func (p *DiplomaticProposal) UnmarshalJSON(raw []byte) error {
	var v DiplomaticProposal
	if err := decodeDiplomaticObject(raw,
		map[string]any{"id": &v.ID, "from_player_id": &v.FromPlayerID, "to_player_id": &v.ToPlayerID, "kind": &v.Kind, "created_turn": &v.CreatedTurn},
		map[string]any{"advance_id": &v.AdvanceID, "argument": &v.Argument, "protocol_generation": &v.ProtocolGeneration, "counter": &v.Counter, "threat": &v.Threat, "initial_second": &v.InitialSecond}); err != nil {
		return err
	}
	if _, err := v.EffectiveOrderedTerms(); err != nil {
		return err
	}
	*p = v
	return nil
}

func validateInitialCompoundState(s State) error {
	r, err := runtimeRulesForState(s)
	if err != nil {
		return err
	}
	if r == nil || r.NativeInitialCompoundVersion != rules.NativeInitialCompoundVersion || !diplomaticV3(&s) {
		return fmt.Errorf("initial compound requires pinned capability and V3 history")
	}
	return nil
}

// ValidateInitialCompoundEvidenceCapability binds otherwise standalone evidence
// to the actual rules selection; the discriminator is not an authority token.
func ValidateInitialCompoundEvidenceCapability(f AIDiplomaticObservation, version string) error {
	if f.Native != nil && f.Native.Negotiation != nil && f.Native.Negotiation.InitialSecond != nil && version != rules.NativeInitialCompoundVersion {
		return fmt.Errorf("initial compound evidence lacks pinned capability")
	}
	return nil
}

func (p *proposeAgreementPayload) UnmarshalJSON(raw []byte) error {
	var v proposeAgreementPayload
	if err := decodeDiplomaticObject(raw, map[string]any{"proposal_id": &v.ProposalID, "target_player_id": &v.TargetPlayerID, "kind": &v.Kind}, map[string]any{"advance_id": &v.AdvanceID, "argument": &v.Argument, "initial_second": &v.InitialSecond}); err != nil {
		return err
	}
	*p = v
	return nil
}
