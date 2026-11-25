package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
)

func (n *DiplomaticNegotiation) UnmarshalJSON(raw []byte) error {
	var v DiplomaticNegotiation
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"proposal": &v.Proposal, "stage": &v.Stage, "resolved_turn": &v.ResolvedTurn, "response_player_id": &v.ResponsePlayerID, "response_accept": &v.ResponseAccept}, nil, map[string]bool{"resolved_turn": true, "response_accept": true}); err != nil {
		return err
	}
	*n = v
	return nil
}
func (d *DiplomaticDirection) UnmarshalJSON(raw []byte) error {
	var v DiplomaticDirection
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"from_player_id": &v.FromPlayerID, "to_player_id": &v.ToPlayerID, "generation": &v.Generation, "latest": &v.Latest, "threats": &v.Threats, "embargo": &v.Embargo, "active_threats": &v.ActiveThreats}, nil, map[string]bool{"latest": true}); err != nil {
		return err
	}
	*d = v
	return nil
}
func (p *DiplomaticPact) UnmarshalJSON(raw []byte) error {
	var v DiplomaticPact
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"a": &v.A, "b": &v.B, "kind": &v.Kind, "from_player_id": &v.FromPlayerID, "to_player_id": &v.ToPlayerID, "generation": &v.Generation, "started_turn": &v.StartedTurn, "ended_turn": &v.EndedTurn}, map[string]any{"pollution_target": &v.PollutionTarget}, map[string]bool{"ended_turn": true}); err != nil {
		return err
	}
	*p = v
	return nil
}
func cloneNativeNegotiationState(previous, next *DiplomaticProtocolState) {
	next.Directions = append([]DiplomaticDirection{}, previous.Directions...)
	for n := range next.Directions {
		d := &next.Directions[n]
		d.ActiveThreats = append([]DiplomaticThreatState{}, previous.Directions[n].ActiveThreats...)
		d.Threats = append([]DiplomaticThreatSlot{}, previous.Directions[n].Threats...)
		for k := range d.Threats {
			d.Threats[k].Latest = cloneDiplomaticThreat(previous.Directions[n].Threats[k].Latest)
			d.Threats[k].Previous = cloneDiplomaticThreat(previous.Directions[n].Threats[k].Previous)
		}
		old := previous.Directions[n]
		d.Latest = cloneDiplomaticNegotiation(old.Latest)
	}
	next.Pacts = append([]DiplomaticPact{}, previous.Pacts...)
	for n := range next.Pacts {
		next.Pacts[n] = next.Pacts[n].Clone()
	}
}
func validateNativeNegotiations(s State) error {
	p := s.DiplomaticProtocol
	maxPolitical := rules.OriginalMaxPlayers - 1
	if len(p.Directions) > maxPolitical*(maxPolitical-1) || len(p.Pacts) > maxPolitical*(maxPolitical-1)/2*7 {
		return fmt.Errorf("native bounded diplomatic slots exceeded")
	}
	indices := map[string]int{}
	for _, policy := range p.Policies {
		player, ok := playerByIDValue(s, policy.PlayerID)
		if !ok || player.NativeIndex == nil {
			return fmt.Errorf("native diplomatic index unavailable")
		}
		indices[player.ID] = *player.NativeIndex
	}
	directions := map[[2]string]bool{}
	expected := map[string]DiplomaticProposal{}
	for _, d := range p.Directions {
		key := [2]string{d.FromPlayerID, d.ToPlayerID}
		if indices[d.FromPlayerID] < 1 || indices[d.ToPlayerID] < 1 || d.FromPlayerID == d.ToPlayerID || directions[key] {
			return fmt.Errorf("invalid/duplicate native directional slot")
		}
		directions[key] = true
		if err := validateNativeThreatSlots(s, d, indices); err != nil {
			return err
		}
		if d.Latest == nil {
			if d.Generation != 0 {
				return fmt.Errorf("native generation lost its latest proof")
			}
			continue
		}
		n := d.Latest
		v := n.Proposal
		id, err := NativeDiplomaticProposalID(indices[d.FromPlayerID], indices[d.ToPlayerID], d.Generation)
		if err != nil || v.ID != id || v.ProtocolGeneration != d.Generation || v.FromPlayerID != d.FromPlayerID || v.ToPlayerID != d.ToPlayerID || v.CreatedTurn < 1 || v.CreatedTurn > s.Phase.Turn {
			return fmt.Errorf("native negotiation birth/direction/generation rebound")
		}
		terms, err := v.EffectiveOrderedTerms()
		if err != nil {
			return err
		}
		if v.InitialSecond != nil {
			if err := validateInitialCompoundState(s); err != nil {
				return err
			}
		}
		for _, term := range terms {
			if err := validateNativeDiplomaticTerm(s, term); err != nil {
				return err
			}
		}
		if v.Counter != nil {
			if v.Counter.CreatedTurn < v.CreatedTurn || v.Counter.CreatedTurn > s.Phase.Turn {
				return fmt.Errorf("invalid actual counter date")
			}
		}
		if n.ResolvedTurn != nil && (*n.ResolvedTurn < v.CreatedTurn || *n.ResolvedTurn > s.Phase.Turn) {
			return fmt.Errorf("invalid actual native resolution date")
		}
		switch n.Stage {
		case diplomaticAwaitReceiver:
			if v.Counter != nil || v.Threat != nil || n.ResolvedTurn != nil || n.ResponseAccept != nil || n.ResponsePlayerID != "" {
				return fmt.Errorf("pending receiver has fabricated outcome")
			}
			expected[v.ID] = v
		case diplomaticAwaitSender:
			if v.Counter == nil || v.Threat != nil || n.ResolvedTurn != nil || n.ResponseAccept != nil || n.ResponsePlayerID != "" {
				return fmt.Errorf("counter has fabricated outcome")
			}
			expected[v.ID] = v
		case diplomaticReceiverRejected:
			if v.Counter != nil || v.Threat != nil || n.ResolvedTurn != nil || n.ResponseAccept == nil || *n.ResponseAccept || n.ResponsePlayerID != v.ToPlayerID {
				return fmt.Errorf("receiver rejection proof mismatch")
			}
		case diplomaticSenderRejected:
			if n.ResolvedTurn == nil || n.ResponseAccept == nil || *n.ResponseAccept || n.ResponsePlayerID != v.FromPlayerID {
				return fmt.Errorf("sender rejection proof mismatch")
			}
		case diplomaticThreatPending:
			if v.Counter != nil || v.Threat == nil || n.ResolvedTurn != nil || n.ResponseAccept != nil || n.ResponsePlayerID != "" {
				return fmt.Errorf("threat message outcome mismatch")
			}
			expected[v.ID] = v
		case diplomaticThreatAccepted, diplomaticThreatRejected:
			if v.Counter != nil || v.Threat == nil || n.ResolvedTurn == nil || n.ResponseAccept == nil || n.ResponsePlayerID != v.ToPlayerID || *n.ResponseAccept != (n.Stage == diplomaticThreatAccepted) {
				return fmt.Errorf("actual threat response mismatch")
			}
		case diplomaticAccepted:
			responder := v.ToPlayerID
			if v.Counter != nil {
				responder = v.FromPlayerID
			}
			if n.ResolvedTurn == nil || n.ResponseAccept == nil || !*n.ResponseAccept || n.ResponsePlayerID != responder {
				return fmt.Errorf("accepted agreement proof mismatch")
			}
		default:
			return fmt.Errorf("unsupported native negotiation stage")
		}
	}
	if len(expected) != len(s.Proposals) {
		return fmt.Errorf("native message queue disagrees with actual live negotiations")
	}
	for _, v := range s.Proposals {
		wanted, ok := expected[v.ID]
		if !ok || !reflect.DeepEqual(wanted, v) {
			return fmt.Errorf("native pending message birth/terms substituted")
		}
		delete(expected, v.ID)
	}
	pacts := map[[3]string]bool{}
	for _, pact := range p.Pacts {
		key := [3]string{pact.A, pact.B, pact.Kind}
		a, b := sortedPlayers(pact.FromPlayerID, pact.ToPlayerID)
		d := nativeDirection(p, pact.FromPlayerID, pact.ToPlayerID, false)
		if !validNativePactKind(pact.Kind) || pact.A >= pact.B || pact.A != a || pact.B != b || pacts[key] || d == nil || pact.Generation == 0 || pact.Generation > d.Generation || pact.StartedTurn < 1 || pact.StartedTurn > s.Phase.Turn || pact.EndedTurn != nil && (*pact.EndedTurn < pact.StartedTurn || *pact.EndedTurn > s.Phase.Turn) {
			return fmt.Errorf("invalid actual native pact slot")
		}
		if err := validateNativePactPollutionTarget(pact, fullNativeTermsSelected(s)); err != nil {
			return err
		}
		pacts[key] = true
	}
	return nil
}

func cloneDiplomaticNegotiation(old *DiplomaticNegotiation) *DiplomaticNegotiation {
	if old == nil {
		return nil
	}
	v := *old
	v.Proposal = cloneDiplomaticProposal(v.Proposal)
	if old.ResolvedTurn != nil {
		x := *old.ResolvedTurn
		v.ResolvedTurn = &x
	}
	if old.ResponseAccept != nil {
		x := *old.ResponseAccept
		v.ResponseAccept = &x
	}
	return &v
}
