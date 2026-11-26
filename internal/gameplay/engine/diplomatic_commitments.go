package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeDiplomaticPollutionTarget struct {
	Version string `json:"version"`
	Level   int    `json:"level"`
}

func (p *NativeDiplomaticPollutionTarget) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPollutionTarget
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticPollutionTarget(v)
	return nil
}
func (p DiplomaticPact) Clone() DiplomaticPact {
	p.EndedTurn = copyMapValue(p.EndedTurn)
	p.PollutionTarget = copyMapValue(p.PollutionTarget)
	return p
}
func fullNativeTermsSelected(s State) bool {
	r, err := readOnlyRuntimeForState(s)
	return err == nil && r != nil && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion
}

// A fact about an ACTUAL active bilateral pact, not a hidden pollution query,
// compliance verdict or permission. Old uncaptured targets remain unavailable.
func NativePollutionPactTarget(s State, actor, peer string) (level int, active bool, err error) {
	if !fullNativeTermsSelected(s) || s.DiplomaticProtocol == nil {
		return 0, false, fmt.Errorf("actual native pollution target profile unavailable")
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return 0, false, err
	}
	if _, err := nativeProtocolParty(s, actor); err != nil {
		return 0, false, err
	}
	if _, err := nativeProtocolParty(s, peer); err != nil {
		return 0, false, err
	}
	if actor == peer {
		return 0, false, fmt.Errorf("pollution pact needs other participant")
	}
	a, b := sortedPlayers(actor, peer)
	for _, p := range s.DiplomaticProtocol.Pacts {
		if p.A == a && p.B == b && p.Kind == "pollution-pact" && p.EndedTurn == nil {
			if p.PollutionTarget == nil || p.PollutionTarget.Version != rules.NativeDiplomaticTermsVersion {
				return 0, false, fmt.Errorf("active pollution pact target unknown")
			}
			return p.PollutionTarget.Level, true, nil
		}
	}
	return 0, false, nil
}

type NativeDiplomaticCommitment struct {
	SourceClock   *NativeSourceAgreementClock `json:"source_clock,omitempty"`
	ProposalID    string                      `json:"proposal_id"`
	Generation    uint64                      `json:"generation"`
	FromPlayerID  string                      `json:"from_player_id"`
	ToPlayerID    string                      `json:"to_player_id"`
	PromisorID    string                      `json:"promisor_id"`
	BeneficiaryID string                      `json:"beneficiary_id"`
	Term          DiplomaticTerm              `json:"term"`
	StartedTurn   int                         `json:"started_turn"`
	EndedTurn     *int                        `json:"ended_turn"`
}
type NativeDiplomaticCommitments struct {
	Version string                       `json:"version"`
	Rows    []NativeDiplomaticCommitment `json:"rows"`
}

func (p *NativeDiplomaticCommitment) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticCommitment
	var v plain
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"proposal_id": &v.ProposalID, "generation": &v.Generation, "from_player_id": &v.FromPlayerID, "to_player_id": &v.ToPlayerID, "promisor_id": &v.PromisorID, "beneficiary_id": &v.BeneficiaryID, "term": &v.Term, "started_turn": &v.StartedTurn, "ended_turn": &v.EndedTurn}, map[string]any{"source_clock": &v.SourceClock}, map[string]bool{"ended_turn": true}); err != nil {
		return err
	}
	*p = NativeDiplomaticCommitment(v)
	return nil
}
func (p *NativeDiplomaticCommitments) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticCommitments
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticCommitments(v)
	return nil
}
func (p NativeDiplomaticCommitment) Clone() NativeDiplomaticCommitment {
	p.Term = p.Term.Clone()
	p.SourceClock = cloneNativeSourceAgreementClock(p.SourceClock)
	p.EndedTurn = copyMapValue(p.EndedTurn)
	return p
}
func cloneNativeCommitments(p *NativeDiplomaticCommitments) *NativeDiplomaticCommitments {
	if p == nil {
		return nil
	}
	next := *p
	next.Rows = make([]NativeDiplomaticCommitment, len(p.Rows))
	for n, row := range p.Rows {
		next.Rows[n] = row.Clone()
	}
	return &next
}
func nativeCommitmentTerm(kind string) bool {
	switch kind {
	case "offer-stop-piracy", "request-stop-piracy", "offer-withdraw-troops", "request-withdraw-troops", "offer-reduce-pollution", "request-reduce-pollution", "offer-honor-pollution-agreement", "request-honor-pollution-agreement":
		return true
	}
	return false
}

const nativeCommitmentCapacity = rules.OriginalMaxPlayers * (rules.OriginalMaxPlayers - 1) * 4 // one slot per directed promise family

func nativeCommitmentKind(kind string) string {
	kind = strings.TrimPrefix(kind, "offer-")
	return strings.TrimPrefix(kind, "request-")
}
func enactNativeCommitment(s *State, p DiplomaticProposal, t DiplomaticTerm) error {
	store := s.DiplomaticProtocol.Commitments
	if store == nil || store.Version != rules.NativeDiplomaticTermsVersion {
		return fmt.Errorf("actual native commitment baseline unavailable")
	}
	from, to := nativeTermTransferParties(p, t)
	clock, err := newNativeSourceAgreementClock(*s)
	if err != nil {
		return err
	}
	if nativeCommitmentKind(t.Kind) == "stop-piracy" {
		for i := range s.TradeRoutes {
			r := &s.TradeRoutes[i]
			if army, ok := armyByID(s, r.PiratingArmyID); r.PiratingArmyID != "" && ok && army.OwnerID == from && tradeRouteSourceOwner(*s, *r) == to {
				r.PiratingArmyID = ""
			}
		}
	}
	row := NativeDiplomaticCommitment{SourceClock: clock, ProposalID: p.ID, Generation: p.ProtocolGeneration, FromPlayerID: p.FromPlayerID, ToPlayerID: p.ToPlayerID, PromisorID: from, BeneficiaryID: to, Term: t.Clone(), StartedTurn: s.Phase.Turn}
	for n, old := range store.Rows {
		if old.PromisorID == from && old.BeneficiaryID == to && nativeCommitmentKind(old.Term.Kind) == nativeCommitmentKind(t.Kind) {
			store.Rows[n] = row
			return nil
		}
	}
	if len(store.Rows) >= nativeCommitmentCapacity {
		return fmt.Errorf("native commitment slot capacity exhausted")
	}
	store.Rows = append(store.Rows, row)
	return nil
}
func endNativeWithdrawCommitments(s *State, a, b string) {
	if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil {
		return
	}
	for n := range s.DiplomaticProtocol.Commitments.Rows {
		row := &s.DiplomaticProtocol.Commitments.Rows[n]
		x, y := sortedPlayers(row.PromisorID, row.BeneficiaryID)
		if x == a && y == b && nativeCommitmentKind(row.Term.Kind) == "withdraw-troops" && row.EndedTurn == nil {
			clock, err := closeNativeSourceAgreementClock(*s, row.SourceClock)
			if err != nil {
				noteNativePhysicalMutation(s, err)
				return
			}
			round := s.Phase.Turn
			row.SourceClock, row.EndedTurn = clock, &round
		}
	}
}
func validateNativeCommitments(s State, r *rules.RuntimeRules) error {
	selected := r != nil && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion
	store := s.DiplomaticProtocol.Commitments
	if !selected {
		if store != nil {
			return fmt.Errorf("legacy protocol acquired full term commitments")
		}
		return nil
	}
	if store == nil || store.Version != rules.NativeDiplomaticTermsVersion || store.Rows == nil || len(store.Rows) > nativeCommitmentCapacity {
		return fmt.Errorf("native commitment baseline unavailable/unbounded")
	}
	seen := map[string]bool{}
	for _, row := range store.Rows {
		direction := nativeDirection(s.DiplomaticProtocol, row.FromPlayerID, row.ToPlayerID, false)
		key := row.PromisorID + "\x00" + row.BeneficiaryID + "\x00" + nativeCommitmentKind(row.Term.Kind)
		from, to := nativeTermTransferParties(DiplomaticProposal{FromPlayerID: row.FromPlayerID, ToPlayerID: row.ToPlayerID}, row.Term)
		if seen[key] || direction == nil || row.Generation == 0 || row.Generation > direction.Generation || row.ProposalID == "" || row.PromisorID != from || row.BeneficiaryID != to || row.StartedTurn < 1 || row.StartedTurn > s.Phase.Turn || row.EndedTurn != nil && (*row.EndedTurn < row.StartedTurn || *row.EndedTurn > s.Phase.Turn) || !nativeCommitmentTerm(row.Term.Kind) {
			return fmt.Errorf("invalid/rebound native commitment")
		}
		seen[key] = true
		fromPlayer, _ := playerByIDValue(s, row.FromPlayerID)
		toPlayer, _ := playerByIDValue(s, row.ToPlayerID)
		if fromPlayer.NativeIndex == nil || toPlayer.NativeIndex == nil {
			return fmt.Errorf("commitment source party unavailable")
		}
		id, err := NativeDiplomaticProposalID(*fromPlayer.NativeIndex, *toPlayer.NativeIndex, row.Generation)
		if err != nil || id != row.ProposalID {
			return fmt.Errorf("commitment proposal birth rebound")
		}
		if err := validateNativeSourceAgreementClock(s, r, row.SourceClock, row.EndedTurn != nil); err != nil {
			return err
		}
		if err := ValidateNativeDiplomaticTermShape(row.Term); err != nil {
			return err
		}
	}
	return nil
}
func OwnNativeDiplomaticCommitments(s State, actor string) ([]NativeDiplomaticCommitment, error) {
	if !fullNativeTermsSelected(s) || s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil {
		return nil, fmt.Errorf("native commitments unavailable")
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return nil, err
	}
	if _, err := nativeProtocolParty(s, actor); err != nil {
		return nil, err
	}
	rows := []NativeDiplomaticCommitment{}
	for _, row := range s.DiplomaticProtocol.Commitments.Rows {
		if row.PromisorID == actor || row.BeneficiaryID == actor {
			rows = append(rows, row.Clone())
		}
	}
	return rows, nil
}

func validateNativePactPollutionTarget(p DiplomaticPact, selected bool) error {
	if p.Kind != "pollution-pact" {
		if p.PollutionTarget != nil {
			return fmt.Errorf("pollution target attached to unrelated pact")
		}
		return nil
	}
	if !selected {
		if p.PollutionTarget != nil {
			return fmt.Errorf("legacy pollution pact acquired target")
		}
		return nil
	}
	if p.PollutionTarget == nil || p.PollutionTarget.Version != rules.NativeDiplomaticTermsVersion || p.PollutionTarget.Level < 0 || p.PollutionTarget.Level > math.MaxInt32 {
		return fmt.Errorf("source pollution pact target missing/invalid")
	}
	return nil
}
