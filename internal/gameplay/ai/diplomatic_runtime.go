package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strconv"
	"strings"
)

const DiplomaticRuntimeVersion = "ctp2-source-diplomatic-runtime-v1"
const maxDiplomaticRuntimeFacts = 4096

// Unknown native attack/intel/cadence facts remain unavailable. The saved native
// constructor values are not certified current totals after unported events.
type DiplomaticPeerState struct {
	PlayerID    string                         `json:"player_id"`
	Regard      retail.DiplomaticRegardState   `json:"regard"`
	RegardKnown bool                           `json:"regard_known"`
	Trust       *int64                         `json:"trust"`
	WarDesire   retail.DiplomaticDecision      `json:"war_desire"`
	History     *retail.DiplomaticHistoryFacts `json:"history"`
}
type DiplomaticRuntimeState struct {
	Version       string                           `json:"version"`
	Identity      ControllerIdentity               `json:"identity"`
	PersonalityID string                           `json:"personality_id"`
	Turn          int                              `json:"turn"`
	Revision      int64                            `json:"revision"`
	Cursor        DiplomaticHistoryCursor          `json:"cursor"`
	Frontier      int64                            `json:"frontier"`
	Draining      bool                             `json:"draining"`
	Facts         []DiplomaticHistoryEntry         `json:"facts"`
	Peers         []DiplomaticPeerState            `json:"peers"`
	Pending       []engine.AIDiplomaticObservation `json:"pending"`
	Results       []engine.AIDiplomaticObservation `json:"results"`
}
type DiplomaticRuntime struct{ state DiplomaticRuntimeState }

func (m DiplomaticRuntime) Snapshot() DiplomaticRuntimeState {
	raw, _ := json.Marshal(m.state)
	var out DiplomaticRuntimeState
	_ = json.Unmarshal(raw, &out)
	return out
}
func validateDiplomaticRuntimeInput(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram) error {
	if _, err := controllerWorkRoot(ctx, input); err != nil {
		return err
	}
	if p == nil || p.ContentHash() != input.CatalogHash || input.Projection.Diplomacy == nil || input.Projection.Diplomacy.DiplomaticHistoryVersion != engine.AIDiplomaticObservationVersion || input.Projection.Turn < 1 || input.EventSequence < 0 || input.Projection.Revision < 0 {
		return fmt.Errorf("diplomatic runtime requires actual bound baseline/program/owner observation")
	}
	return nil
}

// NewDiplomaticRuntime starts only from an explicitly mechanically initialized
// empty constructor, never from a later snapshot or reconstructed zero history.
func NewDiplomaticRuntime(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, personality, version string) (DiplomaticRuntime, error) {
	if err := validateDiplomaticRuntimeInput(ctx, input, p); err != nil {
		return DiplomaticRuntime{}, err
	}
	if version != DiplomaticRuntimeVersion || input.EventSequence != 0 || input.Projection.Revision != 0 || input.Projection.Turn != 1 || input.Work != nil || len(input.Projection.Diplomacy.Proposals) != 0 || len(input.Projection.Diplomacy.Relations) != 0 {
		return DiplomaticRuntime{}, fmt.Errorf("native diplomatic constructor requires explicit fresh baseline")
	}
	record, _, err := originalDiplomaticTraits(p, personality)
	if err != nil {
		return DiplomaticRuntime{}, err
	}
	return DiplomaticRuntime{state: DiplomaticRuntimeState{Version: version, Identity: input.Identity(), PersonalityID: record.Record.ID, Turn: 1, Cursor: DiplomaticHistoryCursor{ActorOrdinal: -1}}}, nil
}
func compareDiplomaticCursor(a, b DiplomaticHistoryCursor) int {
	if a.Sequence < b.Sequence {
		return -1
	}
	if a.Sequence > b.Sequence {
		return 1
	}
	if a.ActorOrdinal == b.ActorOrdinal {
		return 0
	}
	if a.ActorOrdinal == -1 {
		return 1
	}
	if b.ActorOrdinal == -1 {
		return -1
	}
	if a.ActorOrdinal < b.ActorOrdinal {
		return -1
	}
	return 1
}
func applyDiplomaticFact(s *DiplomaticRuntimeState, entry DiplomaticHistoryEntry) error {
	f := entry.Observation
	if err := engine.ValidateAIDiplomaticObservation(f, s.Identity.PlayerID, s.Turn); err != nil {
		return err
	}
	peer := f.FromPlayerID
	if peer == s.Identity.PlayerID {
		peer = f.ToPlayerID
	}
	index := -1
	for n := range s.Peers {
		if s.Peers[n].PlayerID == peer {
			index = n
			break
		}
	}
	if index < 0 {
		state := retail.DiplomaticRegardState{Total: 500, Effective: 500, LastDecayRound: -1}
		for n := range state.Public {
			state.Public[n] = 500
		}
		// No complete attack journal exists yet; never fabricate never-attacked -1.
		s.Peers = append(s.Peers, DiplomaticPeerState{PlayerID: peer, Regard: state})
		index = len(s.Peers) - 1
	}
	ps := &s.Peers[index]
	if (f.Kind == "war" || f.Kind == "peace" || f.Kind == "responded" && f.Accept && f.Term == "peace") && ps.History == nil {
		ps.History = &retail.DiplomaticHistoryFacts{}
	}
	switch f.Kind {
	case "proposed":
		for _, old := range s.Pending {
			if old.ProposalID == f.ProposalID {
				return fmt.Errorf("duplicate/rebound diplomatic proposal")
			}
		}
		for _, old := range s.Results {
			if old.ProposalID == f.ProposalID {
				return fmt.Errorf("resurrected diplomatic proposal")
			}
		}
		s.Pending = append(s.Pending, f)
	case "responded":
		found := -1
		for n, old := range s.Pending {
			if old.ProposalID == f.ProposalID {
				if old.FromPlayerID != f.FromPlayerID || old.ToPlayerID != f.ToPlayerID || old.Term != f.Term || old.AdvanceID != f.AdvanceID || old.CreatedTurn != f.CreatedTurn {
					return fmt.Errorf("substituted diplomatic result")
				}
				found = n
				break
			}
		}
		if found < 0 {
			return fmt.Errorf("diplomatic response missing actual proposal history")
		}
		s.Pending = append(s.Pending[:found], s.Pending[found+1:]...)
		if len(s.Pending) == 0 {
			s.Pending = nil
		}
		s.Results = append(s.Results, f)
		// ProposalAnalysis::ComputeResult uses the COUNTERPART's private policy.
		// An accepted body proves terms/results, NOT a known native regard delta.
		if f.Accept && f.Term == "peace" {
			ps.History.WarActive = false
			ps.History.PeaceActive = true
			end := int64(f.Turn)
			if ps.History.WarStart != nil && *ps.History.WarStart >= 0 {
				ps.History.WarEnd = &end
			}
		}
	case "war":
		start, end := int64(f.Turn), int64(-1)
		ps.History.WarActive = true
		ps.History.PeaceActive = false
		ps.History.WarStart = &start
		ps.History.WarEnd = &end
	case "peace":
		ps.History.WarActive = false
		end := int64(f.Turn)
		if ps.History.WarStart != nil {
			ps.History.WarEnd = &end
		}
	}
	s.Facts = append(s.Facts, entry)
	return nil
}

// ReplayDiplomaticHistory consumes a bounded exact owner prefix. It does not
// infer vanished proposals, unsupported combat events, or foreign statistics.
func ReplayDiplomaticHistory(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, m DiplomaticRuntime, page DiplomaticHistoryPage) (DiplomaticRuntime, error) {
	if err := validateDiplomaticRuntimeInput(ctx, input, p); err != nil {
		return DiplomaticRuntime{}, err
	}
	s := m.Snapshot()
	if s.Version != DiplomaticRuntimeVersion ||
		s.Identity != input.Identity() ||
		s.Turn != input.Projection.Turn ||
		s.Revision > input.Projection.Revision ||
		page.Schema != DiplomaticHistoryPageVersion ||
		page.GameID != input.GameID ||
		page.PlayerID != s.Identity.PlayerID ||
		page.RulesHash != input.RulesHash ||
		page.CatalogHash != input.CatalogHash ||
		page.From != s.Cursor ||
		page.ThroughSequence > input.EventSequence ||
		!s.Draining && page.ThroughSequence != input.EventSequence ||
		s.Draining && s.Frontier != page.ThroughSequence ||
		compareDiplomaticCursor(page.Next, page.From) < 0 ||
		page.Next.Sequence > page.ThroughSequence ||
		page.Next.ActorOrdinal < -1 ||
		page.Complete != (page.Next.Sequence == page.ThroughSequence && page.Next.ActorOrdinal == -1) ||
		len(page.Diplomacy) > 128 ||
		len(page.Diplomacy) > maxDiplomaticRuntimeFacts-len(s.Facts) {
		return DiplomaticRuntime{}, fmt.Errorf("invalid diplomatic history identity/frontier/continuation")
	}
	if page.From.ActorOrdinal >= 0 && (len(page.Diplomacy) == 0 || page.Diplomacy[0].Sequence != page.From.Sequence) {
		return DiplomaticRuntime{}, fmt.Errorf("missing known diplomatic parent remainder")
	}
	previous := page.From
	revision := int64(0)
	if len(s.Facts) > 0 {
		revision = s.Facts[len(s.Facts)-1].Revision
	}
	for _, entry := range page.Diplomacy {
		if err := ctx.Err(); err != nil {
			return DiplomaticRuntime{}, err
		}
		cursor := DiplomaticHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: entry.Observation.Ordinal}
		if entry.Sequence < 1 ||
			entry.Revision < 1 ||
			previous.Sequence == entry.Sequence && entry.Revision != revision ||
			entry.Revision < revision ||
			entry.Revision > input.Projection.Revision ||
			entry.Observation.Ordinal < 0 ||
			compareDiplomaticCursor(cursor, previous) <= 0 ||
			compareDiplomaticCursor(cursor, page.Next) > 0 ||
			previous.Sequence == entry.Sequence && previous.ActorOrdinal >= 0 && entry.Observation.Ordinal != previous.ActorOrdinal+1 ||
			previous.Sequence != entry.Sequence && entry.Observation.Ordinal != 0 {
			return DiplomaticRuntime{}, fmt.Errorf("gapped/reordered diplomatic facts")
		}
		if err := applyDiplomaticFact(&s, entry); err != nil {
			return DiplomaticRuntime{}, err
		}
		previous = cursor
		revision = entry.Revision
	}
	if page.Next.ActorOrdinal >= 0 && (len(page.Diplomacy) == 0 || page.Next != previous) {
		return DiplomaticRuntime{}, fmt.Errorf("missing diplomatic partial-parent remainder")
	}
	s.Cursor = page.Next
	s.Frontier = page.ThroughSequence
	s.Draining = !page.Complete
	s.Revision = input.Projection.Revision
	result := DiplomaticRuntime{state: s}
	if page.Complete && page.ThroughSequence == input.EventSequence {
		if err := reconcileDiplomaticPending(input, result); err != nil {
			return DiplomaticRuntime{}, err
		}
	}
	return result, nil
}
func reconcileDiplomaticPending(input ControllerInput, m DiplomaticRuntime) error {
	observed := input.Projection.Diplomacy.Proposals
	if len(observed) != len(m.state.Pending) {
		return fmt.Errorf("diplomatic pending snapshot/history differs")
	}
	index := make(map[string]engine.AIDiplomaticObservation, len(m.state.Pending))
	for _, f := range m.state.Pending {
		index[f.ProposalID] = f
	}
	for _, proposal := range observed {
		f, ok := index[proposal.ID]
		if !ok || f.FromPlayerID != proposal.FromPlayerID || f.ToPlayerID != proposal.ToPlayerID || f.Term != proposal.Kind || f.AdvanceID != proposal.AdvanceID || proposal.CreatedTurn == nil || *proposal.CreatedTurn != f.CreatedTurn {
			return fmt.Errorf("stale/substituted observed diplomatic proposal")
		}
		delete(index, proposal.ID)
	}
	return nil
}

// PlanDiplomaticReaction implements the source-positive OFFER stop branch only.
// Generic Accept priority is50, Reject uses the pinned priority; reverse native
// callback order plus STRICT ConsiderResponse preserves Reject on equal50.
// REQUEST stop/peace/trade specialists need unavailable intel, so remain unknown.
func PlanDiplomaticReaction(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, m DiplomaticRuntime) (*Candidate, error) {
	if err := validateDiplomaticRuntimeInput(ctx, input, p); err != nil {
		return nil, err
	}
	if m.state.Identity != input.Identity() || m.state.Turn != input.Projection.Turn || m.state.Draining || m.state.Cursor != (DiplomaticHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) {
		return nil, fmt.Errorf("diplomatic reaction requires complete current history")
	}
	if err := reconcileDiplomaticPending(input, m); err != nil {
		return nil, err
	}

	// Constructor policy only: source BeginTurn/NextDiplomaticState cannot be
	// guessed from arbitrary observations or command boundaries.
	if input.Projection.Turn != 1 {
		return nil, fmt.Errorf("native diplomatic turn-phase boundary unavailable")
	}
	var offer *engine.AIDiplomaticObservation
	for n := range m.state.Pending {
		f := &m.state.Pending[n]
		if f.ToPlayerID == input.Projection.ViewerPlayerID && f.Term == "offer-stop-research" {
			offer = f
			break
		}
	}
	if offer == nil {
		return nil, nil
	}
	policy, err := p.Diplomacy("DIPLOMACY_DEFAULT")
	if err != nil {
		return nil, err
	}
	for _, element := range policy.Elements("ProposalElement") {
		if !strings.EqualFold(element.FirstValue("Proposal"), "PROPOSAL_OFFER_STOP_RESEARCH") {
			continue
		}
		accept, e1 := strconv.ParseInt(element.FirstValue("AcceptPriority"), 10, 32)
		reject, e2 := strconv.ParseInt(element.FirstValue("RejectPriority"), 10, 32)
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("missing native response priority")
		}
		if accept <= 0 && reject <= 0 {
			return nil, nil
		}
		yes := accept > 0 && reject < 50
		body, _ := json.Marshal(struct {
			ProposalID string `json:"proposal_id"`
			Accept     bool   `json:"accept"`
		}{offer.ProposalID, yes})
		return &Candidate{Type: engine.CommandRespondAgreement, EntityID: offer.ProposalID, TargetID: offer.FromPlayerID, Payload: body}, nil
	}
	return nil, nil
}
