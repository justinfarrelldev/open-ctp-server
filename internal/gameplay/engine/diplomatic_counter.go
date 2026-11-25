package engine

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const CommandCounterAgreement = "counter-agreement"
const EventAgreementCountered = "agreement.countered"
const (
	diplomaticAwaitReceiver    = "awaiting-receiver"
	diplomaticAwaitSender      = "awaiting-sender"
	diplomaticReceiverRejected = "receiver-rejected"
	diplomaticSenderRejected   = "sender-rejected"
	diplomaticAccepted         = "accepted"
)

type DiplomaticTerm struct {
	Argument  *DiplomaticTermArgument `json:"argument,omitempty"`
	Kind      string                  `json:"kind"`
	AdvanceID string                  `json:"advance_id,omitempty"`
}
type DiplomaticCounter struct {
	Second      DiplomaticTerm `json:"second"`
	CreatedTurn int            `json:"created_turn"`
}
type DiplomaticNegotiation struct {
	Proposal         DiplomaticProposal `json:"proposal"`
	Stage            string             `json:"stage"`
	ResolvedTurn     *int               `json:"resolved_turn"`
	ResponsePlayerID string             `json:"response_player_id"`
	ResponseAccept   *bool              `json:"response_accept"`
}
type DiplomaticDirection struct {
	ActiveThreats []DiplomaticThreatState `json:"active_threats"`
	Embargo       bool                    `json:"embargo"`
	Threats       []DiplomaticThreatSlot  `json:"threats"`
	FromPlayerID  string                  `json:"from_player_id"`
	ToPlayerID    string                  `json:"to_player_id"`
	Generation    uint64                  `json:"generation"`
	Latest        *DiplomaticNegotiation  `json:"latest"`
}
type DiplomaticPact struct {
	PollutionTarget *NativeDiplomaticPollutionTarget `json:"pollution_target,omitempty"`
	A               string                           `json:"a"`
	B               string                           `json:"b"`
	Kind            string                           `json:"kind"`
	FromPlayerID    string                           `json:"from_player_id"`
	ToPlayerID      string                           `json:"to_player_id"`
	Generation      uint64                           `json:"generation"`
	StartedTurn     int                              `json:"started_turn"`
	EndedTurn       *int                             `json:"ended_turn"`
}

func (t *DiplomaticTerm) UnmarshalJSON(raw []byte) error {
	var v DiplomaticTerm
	if err := decodeDiplomaticObject(raw, map[string]any{"kind": &v.Kind}, map[string]any{"advance_id": &v.AdvanceID, "argument": &v.Argument}); err != nil {
		return err
	}
	*t = v
	return nil
}
func (c *DiplomaticCounter) UnmarshalJSON(raw []byte) error {
	var v DiplomaticCounter
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"second": &v.Second, "created_turn": &v.CreatedTurn}); err != nil {
		return err
	}
	*c = v
	return nil
}
func NativeDiplomaticProposalID(fromIndex, toIndex int, generation uint64) (string, error) {
	if fromIndex < 1 || toIndex < 1 || fromIndex >= rules.OriginalMaxPlayers || toIndex >= rules.OriginalMaxPlayers || fromIndex == toIndex || generation == 0 {
		return "", fmt.Errorf("invalid native directional identity")
	}
	return fmt.Sprintf("dip:%d:%d:%d", fromIndex, toIndex, generation), nil
}
func nativeDirection(p *DiplomaticProtocolState, from, to string, create bool) *DiplomaticDirection {
	for n := range p.Directions {
		if p.Directions[n].FromPlayerID == from && p.Directions[n].ToPlayerID == to {
			return &p.Directions[n]
		}
	}
	if !create {
		return nil
	}
	p.Directions = append(p.Directions, DiplomaticDirection{FromPlayerID: from, ToPlayerID: to, Threats: []DiplomaticThreatSlot{}, ActiveThreats: []DiplomaticThreatState{}})
	return &p.Directions[len(p.Directions)-1]
}
func nativeNegotiation(p *DiplomaticProtocolState, id string) (*DiplomaticDirection, *DiplomaticNegotiation) {
	for n := range p.Directions {
		d := &p.Directions[n]
		if d.Latest != nil && d.Latest.Proposal.ID == id {
			return d, d.Latest
		}
	}
	return nil, nil
}
func nativeProtocolParty(s State, actor string) (Player, error) {
	player, exists := playerByIDValue(s, actor)
	if !exists || player.Lifecycle != PlayerActive || isBarbarianPlayer(s, actor) || player.NativeIndex == nil {
		return Player{}, fmt.Errorf("native diplomatic party unavailable")
	}
	for _, policy := range s.DiplomaticProtocol.Policies {
		if policy.PlayerID == actor {
			return player, nil
		}
	}
	return Player{}, fmt.Errorf("native party lacks actual admitted identity")
}
func cloneDiplomaticProposal(p DiplomaticProposal) DiplomaticProposal {
	p.Argument = p.FirstTerm().Argument
	if p.InitialSecond != nil {
		second := p.InitialSecond.Clone()
		p.InitialSecond = &second
	}
	if p.Threat != nil {
		v := *p.Threat
		p.Threat = &v
	}
	if p.Counter != nil {
		v := *p.Counter
		v.Second = v.Second.Clone()
		p.Counter = &v
	}
	return p
}
func validNativePactKind(kind string) bool {
	return kind == "peace" || kind == "ceasefire" || kind == "trade" || kind == "military-pact" || kind == "research-pact" || kind == "pollution-pact" || kind == "alliance"
}
func validNativeTermKind(kind string) bool {
	return extendedNativeTermKind(kind) || nativeMapTerm(kind) || validNativePactKind(kind) || isResearchStopKind(kind) || nativeGoldTerm(kind) || nativeAdvanceTerm(kind)
}
func validateNativeDiplomaticTerm(s State, t DiplomaticTerm) error {
	if err := ValidateNativeDiplomaticTermShape(t); err != nil {
		return err
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return err
	}
	selected := r != nil && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion
	if extendedNativeTermKind(t.Kind) && !selected {
		return fmt.Errorf("full source term profile unavailable")
	}
	if t.Kind == "pollution-pact" {
		if selected && (t.Argument == nil || t.Argument.Pollution == nil) {
			return fmt.Errorf("actual source pollution target required")
		}
		if !selected && t.Argument != nil {
			return fmt.Errorf("old pollution pact has no target profile")
		}
	}
	if nativeMapTerm(t.Kind) {
		r, err := runtimeRulesForState(s)
		if err != nil {
			return err
		}
		if r == nil || r.NativeMapSharingVersion != rules.NativeMapSharingVersion {
			return fmt.Errorf("actual native map profile unavailable")
		}
	}
	if nativeAdvanceTerm(t.Kind) {
		return validateNativeAdvanceTerm(s, t)
	}
	if isResearchStopKind(t.Kind) {
		r, err := runtimeRulesForState(s)
		if err != nil {
			return err
		}
		if r == nil {
			return fmt.Errorf("actual research stop rules unavailable")
		}
		if err := validateResearchStopTerms(s, *r, t.Kind, t.AdvanceID); err != nil {
			return err
		}
	}
	return nil
}
func applyNativeDiplomacyCommand(s *State, c Command) (string, json.RawMessage, error) {
	if s.DiplomaticProtocol == nil {
		return "", nil, fmt.Errorf("actual native diplomatic protocol unavailable")
	}
	if _, err := nativeProtocolParty(*s, c.ActorPlayerID); err != nil {
		return "", nil, err
	}
	switch c.Type {
	case CommandProposeAgreement:
		return proposeNativeAgreement(s, c)
	case CommandRespondAgreement:
		return respondNativeAgreement(s, c)
	case CommandCounterAgreement:
		return counterNativeAgreement(s, c)
	case CommandThreatenAgreement:
		return threatenNativeAgreement(s, c)
	case CommandRespondThreat:
		return respondNativeThreat(s, c)
	case CommandSetEmbargo:
		return applySetEmbargoCommand(s, c)
	case CommandDiplomaticFollowThrough:
		return applyDiplomaticFollowThroughCommand(s, c)
	default:
		return "", nil, fmt.Errorf("unsupported native negotiation command")
	}
}
func proposeNativeAgreement(s *State, c Command) (string, json.RawMessage, error) {
	var payload proposeAgreementPayload
	if err := decodeDiplomaticObject(c.Payload, map[string]any{"proposal_id": &payload.ProposalID, "target_player_id": &payload.TargetPlayerID, "kind": &payload.Kind}, map[string]any{"advance_id": &payload.AdvanceID, "argument": &payload.Argument, "initial_second": &payload.InitialSecond}); err != nil {
		return "", nil, err
	}
	if payload.InitialSecond != nil {
		if err := validateInitialCompoundState(*s); err != nil {
			return "", nil, err
		}
		if err := validateNativeDiplomaticTerm(*s, *payload.InitialSecond); err != nil {
			return "", nil, err
		}
	}
	from, err := nativeProtocolParty(*s, c.ActorPlayerID)
	if err != nil {
		return "", nil, err
	}
	to, err := nativeProtocolParty(*s, payload.TargetPlayerID)
	if err != nil {
		return "", nil, err
	}
	if from.ID == to.ID {
		return "", nil, fmt.Errorf("native proposal requires other party")
	}
	relation := relationForPlayers(*s, from.ID, to.ID)
	if relation == nil || !relation.Contact {
		return "", nil, fmt.Errorf("actual ordinary contact required")
	}
	if err := validateNativeDiplomaticTerm(*s, DiplomaticTerm{Kind: payload.Kind, AdvanceID: payload.AdvanceID, Argument: payload.Argument}); err != nil {
		return "", nil, err
	}
	authored := DiplomaticProposal{FromPlayerID: from.ID, ToPlayerID: to.ID, Kind: payload.Kind, AdvanceID: payload.AdvanceID, Argument: payload.Argument, InitialSecond: payload.InitialSecond}
	terms, err := authored.EffectiveOrderedTerms()
	if err != nil {
		return "", nil, err
	}
	for _, term := range terms {
		if err := validateDiplomaticTermReference(*s, c.ActorPlayerID, authored, term); err != nil {
			return "", nil, err
		}
		if term.Kind == "offer-give-advance" {
			n := nationForID(s, from.NationID)
			if n == nil || !containsString(n.Advances, term.AdvanceID) {
				return "", nil, fmt.Errorf("cannot offer an unowned advance")
			}
		}
	}
	d := nativeDirection(s.DiplomaticProtocol, from.ID, to.ID, true)
	if d.Generation == math.MaxUint64 {
		return "", nil, fmt.Errorf("native directional generation exhausted")
	}
	generation := d.Generation + 1
	id, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, generation)
	if err != nil || id != payload.ProposalID {
		return "", nil, fmt.Errorf("native proposal birth/generation mismatch")
	}
	// A real new proposal supersedes ONLY its own direction. Opposite messages,
	// actual pacts and generation highwaters are not erased or rebound.
	if d.Latest != nil {
		for n := range d.Threats {
			threat := d.Threats[n].Latest
			if threat != nil && threat.Status == threatPending {
				endDiplomaticThreat(threat, s.Phase.Turn, threatSuperseded)
			}
		}
		removeNativePendingMessage(s, d.Latest.Proposal.ID)
	}
	proposal := DiplomaticProposal{InitialSecond: payload.InitialSecond, ID: id, FromPlayerID: from.ID, ToPlayerID: to.ID, Kind: payload.Kind, AdvanceID: payload.AdvanceID, Argument: payload.Argument, CreatedTurn: s.Phase.Turn, ProtocolGeneration: generation}
	d.Generation = generation
	d.Latest = &DiplomaticNegotiation{Proposal: proposal, Stage: diplomaticAwaitReceiver}
	s.Proposals = append(s.Proposals, cloneDiplomaticProposal(proposal))
	recordNativeNegotiationObservation(s, c, *d.Latest)
	body, _ := json.Marshal(proposal)
	return EventAgreementProposed, body, nil
}
func counterNativeAgreement(s *State, c Command) (string, json.RawMessage, error) {
	var id string
	var second DiplomaticTerm
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"proposal_id": &id, "second": &second}); err != nil {
		return "", nil, err
	}
	_, n := nativeNegotiation(s.DiplomaticProtocol, id)
	if n == nil || n.Stage != diplomaticAwaitReceiver || n.Proposal.ToPlayerID != c.ActorPlayerID || n.Proposal.Counter != nil || n.Proposal.InitialSecond != nil {
		return "", nil, fmt.Errorf("counter lacks actual receiver initiative/birth")
	}
	if err := validateNativeDiplomaticTerm(*s, second); err != nil {
		return "", nil, err
	}
	if err := validateDiplomaticTermReference(*s, c.ActorPlayerID, n.Proposal, second); err != nil {
		return "", nil, err
	}
	n.Proposal.Counter = &DiplomaticCounter{Second: second, CreatedTurn: s.Phase.Turn}
	n.Stage = diplomaticAwaitSender
	if err := replaceNativePendingMessage(s, n.Proposal); err != nil {
		return "", nil, err
	}
	recordNativeNegotiationObservation(s, c, *n)
	body, _ := json.Marshal(n.Proposal)
	return EventAgreementCountered, body, nil
}
func respondNativeAgreement(s *State, c Command) (string, json.RawMessage, error) {
	var payload respondAgreementPayload
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"proposal_id": &payload.ProposalID, "accept": &payload.Accept}); err != nil {
		return "", nil, err
	}
	_, n := nativeNegotiation(s.DiplomaticProtocol, payload.ProposalID)
	if n == nil {
		return "", nil, fmt.Errorf("retired/foreign native negotiation")
	}
	expected := n.Proposal.ToPlayerID
	switch n.Stage {
	case diplomaticAwaitReceiver:
	case diplomaticAwaitSender:
		expected = n.Proposal.FromPlayerID
	case diplomaticReceiverRejected:
		expected = n.Proposal.FromPlayerID
		if payload.Accept {
			return "", nil, fmt.Errorf("receiver rejection is not an offer")
		}
	default:
		return "", nil, fmt.Errorf("native negotiation already terminal/wrong stage")
	}
	if c.ActorPlayerID != expected {
		return "", nil, fmt.Errorf("native response initiative mismatch")
	}
	if payload.Accept {
		terms, err := n.Proposal.EffectiveOrderedTerms()
		if err != nil {
			return "", nil, err
		}
		for _, term := range terms {
			if err := validateNativeDiplomaticTerm(*s, term); err != nil {
				return "", nil, err
			}
		}
		if err := preflightNativeDiplomaticTermEffects(*s, n.Proposal, terms); err != nil {
			return "", nil, err
		}
		for _, term := range terms {
			if err := enactNativeDiplomaticTerm(s, n.Proposal, term); err != nil {
				return "", nil, err
			}
		}
		_, n = nativeNegotiation(s.DiplomaticProtocol, payload.ProposalID)
		n.Stage = diplomaticAccepted
		round := s.Phase.Turn
		n.ResolvedTurn = &round
	} else if c.ActorPlayerID == n.Proposal.FromPlayerID {
		n.Stage = diplomaticSenderRejected
		round := s.Phase.Turn
		n.ResolvedTurn = &round
	} else {
		n.Stage = diplomaticReceiverRejected
	}
	actor, accepted := c.ActorPlayerID, payload.Accept
	n.ResponsePlayerID = actor
	n.ResponseAccept = &accepted
	removeNativePendingMessage(s, n.Proposal.ID)
	recordNativeNegotiationObservation(s, c, *n)
	body, _ := json.Marshal(n)
	return EventAgreementResponded, body, nil
}
func replaceNativePendingMessage(s *State, p DiplomaticProposal) error {
	for n := range s.Proposals {
		if s.Proposals[n].ID == p.ID {
			s.Proposals[n] = cloneDiplomaticProposal(p)
			return nil
		}
	}
	return fmt.Errorf("native pending message disappeared without actual response")
}
func removeNativePendingMessage(s *State, id string) {
	for n := range s.Proposals {
		if s.Proposals[n].ID == id {
			s.Proposals = append(s.Proposals[:n], s.Proposals[n+1:]...)
			return
		}
	}
}
func enactNativeDiplomaticTerm(s *State, proposal DiplomaticProposal, term DiplomaticTerm) error {
	if nativeCommitmentTerm(term.Kind) {
		return enactNativeCommitment(s, proposal, term)
	}
	if term.Kind == "offer-end-embargo" || term.Kind == "request-end-embargo" {
		from, to := nativeTermTransferParties(proposal, term)
		d := nativeDirection(s.DiplomaticProtocol, from, to, false)
		if d == nil || !d.Embargo {
			return nil
		}
		return setNativeDiplomaticEmbargo(s, from, to, false)
	}
	if extendedNativeTermKind(term.Kind) {
		return enactDiplomaticCountryTerm(s, proposal, term)
	}
	if nativeMapTerm(term.Kind) {
		return enactNativeMapTerm(s, proposal, term)
	}
	if nativeAdvanceTerm(term.Kind) {
		return enactNativeAdvanceTerm(s, proposal, term)
	}
	if nativeGoldTerm(term.Kind) {
		enactNativeGoldTerm(s, proposal, term)
		return nil
	}
	relation := ensureRelation(s, proposal.FromPlayerID, proposal.ToPlayerID)
	if isResearchStopKind(term.Kind) {
		copy := proposal
		copy.Kind = term.Kind
		copy.AdvanceID = term.AdvanceID
		return enactResearchStop(s, relation, copy)
	}
	a, b := sortedPlayers(proposal.FromPlayerID, proposal.ToPlayerID)
	pact := DiplomaticPact{A: a, B: b, Kind: term.Kind, FromPlayerID: proposal.FromPlayerID, ToPlayerID: proposal.ToPlayerID, Generation: proposal.ProtocolGeneration, StartedTurn: s.Phase.Turn}
	if term.Kind == "pollution-pact" && term.Argument != nil {
		pact.PollutionTarget = &NativeDiplomaticPollutionTarget{Version: rules.NativeDiplomaticTermsVersion, Level: *term.Argument.Pollution}
	}
	found := false
	for n := range s.DiplomaticProtocol.Pacts {
		old := &s.DiplomaticProtocol.Pacts[n]
		if old.A == a && old.B == b && old.Kind == term.Kind {
			*old = pact
			found = true
			break
		}
	}
	if !found {
		s.DiplomaticProtocol.Pacts = append(s.DiplomaticProtocol.Pacts, pact)
	}
	switch term.Kind {
	case "peace":
		removeWar(s, proposal.FromPlayerID, proposal.ToPlayerID)
		relation.Treaty = "peace"
	case "ceasefire":
		removeWar(s, proposal.FromPlayerID, proposal.ToPlayerID)
	case "trade":
		relation.Trade = true
	}
	return nil
}
func NativeDiplomaticPactActive(s State, a, b, kind string) bool {
	if s.DiplomaticProtocol == nil {
		return false
	}
	a, b = sortedPlayers(a, b)
	for _, p := range s.DiplomaticProtocol.Pacts {
		if p.A == a && p.B == b && p.Kind == kind {
			return p.EndedTurn == nil
		}
	}
	return false
}

func endNativeDiplomaticPactsForWar(s *State, a, b string) {
	if s.DiplomaticProtocol == nil {
		return
	}
	a, b = sortedPlayers(a, b)
	if NativeDiplomaticPactActive(*s, a, b, "ceasefire") && s.NativeDiplomacy != nil {
		// Source LogViolationEvent(CEASEFIRE) writes m_hotwarAttackedMe.
		// The actual global date/violation callback is not joined here: lose
		// the constructor sentinel for BOTH affected parties, never invent a
		// date from the server year or silently preserve "never attacked".
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			other, known := playerByIDValue(*s, pair[1])
			if row := nativeDiplomaticParticipantFor(s, pair[0]); row != nil && row.Hotwar != nil && known && other.NativeIndex != nil && *other.NativeIndex >= 0 && *other.NativeIndex < len(row.Hotwar.Attacks) {
				row.Hotwar.Attacks[*other.NativeIndex] = nil
			}
		}
	}
	for n := range s.DiplomaticProtocol.Pacts {
		pact := &s.DiplomaticProtocol.Pacts[n]
		if pact.A == a && pact.B == b && pact.EndedTurn == nil {
			if fullNativeTermsSelected(*s) && pact.Kind == "pollution-pact" {
				continue
			}
			round := s.Phase.Turn
			pact.EndedTurn = &round
		}
	}
	endNativeWithdrawCommitments(s, a, b)
	if fullNativeTermsSelected(*s) {
		return
	}
	// The absent full-terms profile retains its earlier V3 stop cancellation. Only a
	// genuine active->ended edge receives an end date/actual owner observation.
	relation := relationForPlayers(*s, a, b)
	if relation != nil {
		for n := range relation.ResearchStops {
			stop := &relation.ResearchStops[n]
			if stop.EndedTurn == nil {
				clock, err := closeNativeSourceAgreementClock(*s, stop.SourceClock)
				if err != nil {
					noteNativePhysicalMutation(s, err)
					return
				}
				stop.SourceClock = clock
				recordDiplomaticStopEnd(s, *stop)
				round := s.Phase.Turn
				stop.EndedTurn = &round
			}
		}
	}
}
