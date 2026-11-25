package engine

import (
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const CommandThreatenAgreement = "threaten-agreement"
const CommandRespondThreat = "respond-threat"
const EventAgreementThreatened = "agreement.threatened"
const EventThreatResponded = "agreement.threat_responded"
const (
	diplomaticThreatPending  = "threat-pending"
	diplomaticThreatAccepted = "threat-accepted"
	diplomaticThreatRejected = "threat-rejected"
	threatPending            = "pending"
	threatActive             = "active"
	threatAccepted           = "accepted"
	threatSuperseded         = "superseded"
)

type DiplomaticThreatDetail struct {
	Kind   string `json:"kind"`
	CityID string `json:"city_id,omitempty"`
}
type DiplomaticThreatState struct {
	ID                  string                 `json:"id"`
	ProposalID          string                 `json:"proposal_id"`
	Generation          uint64                 `json:"generation"`
	FromPlayerID        string                 `json:"from_player_id"`
	ToPlayerID          string                 `json:"to_player_id"`
	ProposalCreatedTurn int                    `json:"proposal_created_turn"`
	CreatedTurn         int                    `json:"created_turn"`
	Detail              DiplomaticThreatDetail `json:"detail"`
	Status              string                 `json:"status"`
	EndedTurn           *int                   `json:"ended_turn"`
}
type DiplomaticThreatSlot struct {
	Kind     string                 `json:"kind"`
	Latest   *DiplomaticThreatState `json:"latest"`
	Previous *DiplomaticThreatState `json:"previous"`
}

func (t *DiplomaticThreatDetail) UnmarshalJSON(raw []byte) error {
	var v DiplomaticThreatDetail
	if err := decodeDiplomaticObject(raw, map[string]any{"kind": &v.Kind}, map[string]any{"city_id": &v.CityID}); err != nil {
		return err
	}
	*t = v
	return nil
}
func validDiplomaticThreatKind(kind string) bool {
	return kind == "declare-war" || kind == "trade-embargo" || kind == "destroy-city"
}
func threatSlot(d *DiplomaticDirection, kind string, create bool) *DiplomaticThreatSlot {
	for n := range d.Threats {
		if d.Threats[n].Kind == kind {
			return &d.Threats[n]
		}
	}
	if !create {
		return nil
	}
	d.Threats = append(d.Threats, DiplomaticThreatSlot{Kind: kind})
	return &d.Threats[len(d.Threats)-1]
}
func cloneDiplomaticThreat(t *DiplomaticThreatState) *DiplomaticThreatState {
	if t == nil {
		return nil
	}
	v := *t
	if t.EndedTurn != nil {
		x := *t.EndedTurn
		v.EndedTurn = &x
	}
	return &v
}
func endDiplomaticThreat(t *DiplomaticThreatState, round int, status string) {
	if t.EndedTurn == nil {
		v := round
		t.EndedTurn = &v
		t.Status = status
	}
}

// OwnActiveDiplomaticThreat returns an owned sender-side real threat. A pending
// message is NOT active; unavailable legacy policy is not a known empty list.
func OwnActiveDiplomaticThreat(s State, owner, target, kind string) (*DiplomaticThreatState, bool) {
	if s.DiplomaticProtocol == nil || !validDiplomaticThreatKind(kind) {
		return nil, false
	}
	enrolled := false
	for _, policy := range s.DiplomaticProtocol.Policies {
		if policy.PlayerID == owner {
			enrolled = true
			break
		}
	}
	if !enrolled {
		return nil, false
	}
	d := nativeDirection(s.DiplomaticProtocol, owner, target, false)
	if d == nil {
		return nil, true
	}
	return cloneDiplomaticThreat(oldestNativeActiveThreat(d, kind)), true
}
func nativeThreatCityKnown(s State, actor, target, id string) bool {
	for _, seen := range s.Fog {
		if seen.PlayerID == actor && seen.CityID == id && seen.CityOwnerID == target {
			return true
		}
	}
	visible := MovementSight(s, actor, false)
	for _, city := range s.Cities {
		if city.ID == id && city.OwnerID == target && visible[city.TileID] {
			return true
		}
	}
	return false
}
func threatenNativeAgreement(s *State, c Command) (string, json.RawMessage, error) {
	var id string
	var detail DiplomaticThreatDetail
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"proposal_id": &id, "threat": &detail}); err != nil {
		return "", nil, err
	}
	d, n := nativeNegotiation(s.DiplomaticProtocol, id)
	if n == nil || n.Proposal.InitialSecond != nil || n.Proposal.FromPlayerID != c.ActorPlayerID || (n.Stage != diplomaticReceiverRejected && n.Stage != diplomaticAwaitSender) {
		return "", nil, fmt.Errorf("threat requires actual original sender initiative")
	}
	if !validDiplomaticThreatKind(detail.Kind) || detail.Kind != "destroy-city" && detail.CityID != "" || detail.Kind == "destroy-city" && (detail.CityID == "" || !nativeThreatCityKnown(*s, c.ActorPlayerID, n.Proposal.ToPlayerID, detail.CityID)) {
		return "", nil, fmt.Errorf("unsupported/unknown native threat target")
	}
	slot := threatSlot(d, detail.Kind, true)
	if slot.Latest != nil && slot.Latest.EndedTurn != nil {
		slot.Previous = cloneDiplomaticThreat(slot.Latest)
	}
	slot.Latest = &DiplomaticThreatState{ID: id + ":threat:" + detail.Kind, ProposalID: id, Generation: n.Proposal.ProtocolGeneration, FromPlayerID: n.Proposal.FromPlayerID, ToPlayerID: n.Proposal.ToPlayerID, ProposalCreatedTurn: n.Proposal.CreatedTurn, CreatedTurn: s.Phase.Turn, Detail: detail, Status: threatPending}
	// AddAgreement1254 accepts ORIGINAL sender proposal after a threat, not the
	// receiver counter. Correct AI-069 original S/R; never copy the wrong sender.
	n.Proposal.Counter = nil
	n.Proposal.Threat = &detail
	n.Stage = diplomaticThreatPending
	n.ResolvedTurn = nil
	n.ResponseAccept = nil
	n.ResponsePlayerID = ""
	removeNativePendingMessage(s, id)
	s.Proposals = append(s.Proposals, cloneDiplomaticProposal(n.Proposal))
	recordNativeNegotiationObservation(s, c, *n)
	body, _ := json.Marshal(n.Proposal)
	return EventAgreementThreatened, body, nil
}
func respondNativeThreat(s *State, c Command) (string, json.RawMessage, error) {
	var payload respondAgreementPayload
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"proposal_id": &payload.ProposalID, "accept": &payload.Accept}); err != nil {
		return "", nil, err
	}
	d, n := nativeNegotiation(s.DiplomaticProtocol, payload.ProposalID)
	if n == nil || n.Stage != diplomaticThreatPending || n.Proposal.ToPlayerID != c.ActorPlayerID || n.Proposal.Threat == nil {
		return "", nil, fmt.Errorf("threat response lacks actual receiver/message birth")
	}
	slot := threatSlot(d, n.Proposal.Threat.Kind, false)
	if slot == nil || slot.Latest == nil || slot.Latest.ProposalID != n.Proposal.ID || slot.Latest.Generation != n.Proposal.ProtocolGeneration || slot.Latest.Status != threatPending {
		return "", nil, fmt.Errorf("threat response borrowed another generation")
	}
	if !payload.Accept && nativeActiveThreatCount(s.DiplomaticProtocol, n.Proposal.FromPlayerID) >= NativeDiplomaticActiveThreatCapacity {
		return "", nil, fmt.Errorf("native owner active threat capacity exhausted")
	}
	if payload.Accept {
		first := n.Proposal.FirstTerm()
		if err := validateNativeDiplomaticTerm(*s, first); err != nil {
			return "", nil, err
		}
		if err := preflightNativeDiplomaticTermEffects(*s, n.Proposal, []DiplomaticTerm{first}); err != nil {
			return "", nil, err
		}
		if err := enactNativeDiplomaticTerm(s, n.Proposal, first); err != nil {
			return "", nil, err
		}
		d, n = nativeNegotiation(s.DiplomaticProtocol, payload.ProposalID)
		slot = threatSlot(d, n.Proposal.Threat.Kind, false)
		n.Stage = diplomaticThreatAccepted
		endDiplomaticThreat(slot.Latest, s.Phase.Turn, threatAccepted)
	} else {
		n.Stage = diplomaticThreatRejected
		slot.Latest.Status = threatActive
		d.ActiveThreats = append(d.ActiveThreats, *cloneDiplomaticThreat(slot.Latest))
	}
	round := s.Phase.Turn
	accepted := payload.Accept
	n.ResolvedTurn = &round
	n.ResponsePlayerID = c.ActorPlayerID
	n.ResponseAccept = &accepted
	removeNativePendingMessage(s, n.Proposal.ID)
	recordNativeNegotiationObservation(s, c, *n)
	body, _ := json.Marshal(n)
	return EventThreatResponded, body, nil
}

const NativeDiplomaticActiveThreatCapacity = rules.OriginalDiplomaticActiveThreatCapacity

func nativeActiveThreatCount(p *DiplomaticProtocolState, owner string) int {
	count := 0
	for _, d := range p.Directions {
		if d.FromPlayerID == owner {
			count += len(d.ActiveThreats)
		}
	}
	return count
}
func oldestNativeActiveThreat(d *DiplomaticDirection, kind string) *DiplomaticThreatState {
	if d == nil {
		return nil
	}
	for n := range d.ActiveThreats {
		if d.ActiveThreats[n].Detail.Kind == kind {
			return &d.ActiveThreats[n]
		}
	}
	return nil
}
func retireNativeActiveThreat(d *DiplomaticDirection, id string, round int, status string) error {
	for n := range d.ActiveThreats {
		if d.ActiveThreats[n].ID != id {
			continue
		}
		closed := cloneDiplomaticThreat(&d.ActiveThreats[n])
		endDiplomaticThreat(closed, round, status)
		slot := threatSlot(d, closed.Detail.Kind, true)
		if slot.Latest != nil && slot.Latest.ID == id {
			slot.Latest = closed
		} else {
			slot.Previous = closed
		}
		d.ActiveThreats = append(d.ActiveThreats[:n], d.ActiveThreats[n+1:]...)
		return nil
	}
	return fmt.Errorf("actual active threat birth unavailable")
}
