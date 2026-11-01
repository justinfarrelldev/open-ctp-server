package engine

import (
	"fmt"
	"reflect"
)

func (t *DiplomaticThreatState) UnmarshalJSON(raw []byte) error {
	var v DiplomaticThreatState
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"id": &v.ID, "proposal_id": &v.ProposalID, "generation": &v.Generation, "from_player_id": &v.FromPlayerID, "to_player_id": &v.ToPlayerID, "proposal_created_turn": &v.ProposalCreatedTurn, "created_turn": &v.CreatedTurn, "detail": &v.Detail, "status": &v.Status, "ended_turn": &v.EndedTurn}, nil, map[string]bool{"ended_turn": true}); err != nil {
		return err
	}
	*t = v
	return nil
}
func (t *DiplomaticThreatSlot) UnmarshalJSON(raw []byte) error {
	var v DiplomaticThreatSlot
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"kind": &v.Kind, "latest": &v.Latest, "previous": &v.Previous}, nil, map[string]bool{"previous": true}); err != nil {
		return err
	}
	*t = v
	return nil
}
func validateNativeThreatSlots(s State, d DiplomaticDirection, indices map[string]int) error {
	if d.Threats == nil || len(d.Threats) > 3 || d.ActiveThreats == nil || len(d.ActiveThreats) > NativeDiplomaticActiveThreatCapacity || nativeActiveThreatCount(s.DiplomaticProtocol, d.FromPlayerID) > NativeDiplomaticActiveThreatCapacity {
		return fmt.Errorf("invalid native threat slot set")
	}
	activeByID := map[string]DiplomaticThreatState{}
	lastGeneration := uint64(0)
	for _, t := range d.ActiveThreats {
		if t.Status != threatActive || t.EndedTurn != nil || t.Generation <= lastGeneration {
			return fmt.Errorf("invalid active FIFO threat state/order")
		}
		lastGeneration = t.Generation
		id, err := NativeDiplomaticProposalID(indices[d.FromPlayerID], indices[d.ToPlayerID], t.Generation)
		if err != nil || t.ProposalID != id || t.ID != id+":threat:"+t.Detail.Kind || t.Generation > d.Generation || t.FromPlayerID != d.FromPlayerID || t.ToPlayerID != d.ToPlayerID || !validDiplomaticThreatKind(t.Detail.Kind) || t.Detail.Kind == "destroy-city" != (t.Detail.CityID != "") || t.ProposalCreatedTurn < 1 || t.CreatedTurn < t.ProposalCreatedTurn || t.CreatedTurn > s.Phase.Turn {
			return fmt.Errorf("active native threat birth/direction rebound")
		}
		activeByID[t.ID] = t
	}
	seen := map[string]bool{}
	for _, slot := range d.Threats {
		if !validDiplomaticThreatKind(slot.Kind) || seen[slot.Kind] || slot.Latest == nil {
			return fmt.Errorf("duplicate/missing native threat proof")
		}
		seen[slot.Kind] = true
		for n, t := range []*DiplomaticThreatState{slot.Latest, slot.Previous} {
			if t == nil {
				continue
			}
			id, err := NativeDiplomaticProposalID(indices[d.FromPlayerID], indices[d.ToPlayerID], t.Generation)
			if err != nil || t.ProposalID != id || t.ID != id+":threat:"+slot.Kind || t.Generation > d.Generation || t.FromPlayerID != d.FromPlayerID || t.ToPlayerID != d.ToPlayerID || t.Detail.Kind != slot.Kind || t.Detail.Kind == "destroy-city" && t.Detail.CityID == "" || t.Detail.Kind != "destroy-city" && t.Detail.CityID != "" || t.ProposalCreatedTurn < 1 || t.CreatedTurn < t.ProposalCreatedTurn || t.CreatedTurn > s.Phase.Turn || t.EndedTurn != nil && (*t.EndedTurn < t.CreatedTurn || *t.EndedTurn > s.Phase.Turn) {
				return fmt.Errorf("native threat birth/direction/target/date rebound")
			}
			switch t.Status {
			case threatPending, threatActive:
				if t.EndedTurn != nil || n == 1 {
					return fmt.Errorf("live threat has fabricated close/previous slot")
				}
			case threatAccepted, threatSuperseded, threatFollowedThrough:
				if t.EndedTurn == nil {
					return fmt.Errorf("closed threat missing first end")
				}
			default:
				return fmt.Errorf("unsupported native threat status")
			}
			if t.Status == threatActive {
				if active, ok := activeByID[t.ID]; !ok || !reflect.DeepEqual(active, *t) {
					return fmt.Errorf("active latest slot lacks exact authoritative FIFO threat")
				}
			}
			if t.Status == threatPending && (d.Latest == nil || d.Latest.Proposal.ID != t.ProposalID || d.Latest.Stage != diplomaticThreatPending || d.Latest.Proposal.Threat == nil || *d.Latest.Proposal.Threat != t.Detail) {
				return fmt.Errorf("threat message lacks actual live negotiation")
			}
		}
		if slot.Previous != nil && (slot.Previous.Generation >= slot.Latest.Generation) {
			return fmt.Errorf("native threat supersession did not advance actual birth")
		}
	}
	return nil
}
