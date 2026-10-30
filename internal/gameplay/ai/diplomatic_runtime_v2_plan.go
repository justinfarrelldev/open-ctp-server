package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strconv"
)

type PersistentDiplomaticPlan struct {
	Memory            PersistentDiplomacy
	Command           *Candidate
	Checkpoint        *engine.AIWorkTransition
	HistoryPending    bool
	AttributesPending bool
	NeedsStrategy     bool
	Known             bool
}

func reconcilePersistentDiplomaticPending(in ControllerInput, s PersistentDiplomaticState) error {
	if in.Projection.Diplomacy == nil || len(in.Projection.Diplomacy.Proposals) != len(s.Pending) {
		return fmt.Errorf("pending diplomacy snapshot/history disagrees")
	}
	index := map[string]engine.AIDiplomaticObservation{}
	for _, v := range s.Pending {
		index[v.Fact.ProposalID] = v.Fact
	}
	for _, v := range in.Projection.Diplomacy.Proposals {
		f, ok := index[v.ID]
		if !ok || v.FromPlayerID != f.FromPlayerID || v.ToPlayerID != f.ToPlayerID || v.Kind != f.Term || v.AdvanceID != f.AdvanceID || v.CreatedTurn == nil || *v.CreatedTurn != f.CreatedTurn {
			return fmt.Errorf("substituted pending diplomatic observation")
		}
		delete(index, v.ID)
	}
	return nil
}
func planPersistentDiplomaticReaction(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, s PersistentDiplomaticState) (*Candidate, bool, error) {
	if s.AttributesPending || s.NeedsStrategy || s.Turn != in.Projection.Turn || s.Draining || s.Cursor != (DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
		return nil, false, fmt.Errorf("diplomatic reaction requires exact completed source phase/history")
	}
	if err := reconcilePersistentDiplomaticPending(in, s); err != nil {
		return nil, false, err
	}
	indexed, _, err := originalDiplomaticTraits(p, s.PersonalityID)
	if err != nil {
		return nil, false, err
	}
	has := originalPersonalityPredicate(indexed.Record)
	for _, pending := range s.Pending {
		f := pending.Fact
		if f.ToPlayerID != in.Identity().PlayerID {
			continue
		}
		if sourceDiplomaticProposalID(f.Term) == "" {
			return nil, false, nil
		}
		var peer *PersistentDiplomaticPeer
		for n := range s.Peers {
			if s.Peers[n].PlayerID == f.FromPlayerID {
				peer = &s.Peers[n]
				break
			}
		}
		if peer == nil {
			return nil, false, fmt.Errorf("incoming proposal lacks observed peer")
		}
		element, known, err := persistentProposalElement(p, *peer, f.Term)
		if err != nil {
			return nil, false, err
		}
		if !known {
			return nil, false, nil
		}
		accept, e1 := strconv.ParseInt(element.FirstValue("AcceptPriority"), 10, 32)
		reject, e2 := strconv.ParseInt(element.FirstValue("RejectPriority"), 10, 32)
		if e1 != nil || e2 != nil {
			return nil, false, fmt.Errorf("native response getter missing")
		}
		priority := int64(-1)
		yes := false
		if reject > 0 {
			priority = reject
		}
		if accept > 0 && 50 > priority {
			priority = 50
			yes = true
		}
		// StopResearch specialization's own personality guard is independently
		// decisive; never require its irrelevant unknown foreign strength/research.
		fails := s.Source.Traits.Evil && s.Source.Traits.Lawful || s.Source.Traits.Aggressive && has("Discovery", "Scientist")
		if f.Term == "request-stop-research" && fails {
			if reject > priority {
				priority = reject
				yes = false
			}
		} else if f.Term != "offer-stop-research" {
			// Unknown specialist outcomes cannot matter if even their greatest source
			// priority cannot STRICTLY beat the already selected generic response.
			if max(accept, reject) > priority {
				return nil, false, nil
			}
		}
		if priority <= 0 {
			return nil, true, nil
		}
		raw, _ := json.Marshal(struct {
			ProposalID string `json:"proposal_id"`
			Accept     bool   `json:"accept"`
		}{f.ProposalID, yes})
		return &Candidate{Type: engine.CommandRespondAgreement, EntityID: f.ProposalID, TargetID: f.FromPlayerID, Payload: raw}, true, nil
	}
	return nil, s.MotivationsComplete, nil
}

// Owner-only real history drives multi-turn progress; each actual BeginTurn
// yields before new strategy. Reload this component from batch.Input() after
// appending an intermediate checkpoint, then obtain the trusted phase proof.
func PlanPersistentDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, source PersistentDiplomaticHistorySource) (PersistentDiplomaticPlan, error) {
	if p == nil {
		return PersistentDiplomaticPlan{}, fmt.Errorf("persistent plan needs pinned program")
	}
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return PersistentDiplomaticPlan{}, err
	}
	current := DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}
	for n := 0; n < 4 && !m.state.NeedsStrategy && m.state.Cursor != current; n++ {
		if source == nil {
			return PersistentDiplomaticPlan{}, fmt.Errorf("actual V2 owner history unavailable")
		}
		target := in.EventSequence
		if m.state.Draining {
			target = m.state.Frontier
		}
		page, err := source.DiplomaticObservationHistoryV2(ctx, in.GameID, in.Identity().PlayerID, target, m.state.Cursor, 128)
		if err != nil {
			return PersistentDiplomaticPlan{}, err
		}
		if page.Next == m.state.Cursor {
			return PersistentDiplomaticPlan{}, fmt.Errorf("persistent owner history made no progress")
		}
		m, err = ReplayPersistentDiplomacy(ctx, in, p, m, page)
		if err != nil {
			return PersistentDiplomaticPlan{}, err
		}
	}
	result := PersistentDiplomaticPlan{Memory: m, AttributesPending: m.state.AttributesPending, NeedsStrategy: m.state.NeedsStrategy, HistoryPending: m.state.Cursor != current}
	var err error
	if !result.AttributesPending && !result.NeedsStrategy && !result.HistoryPending {
		result.Command, result.Known, err = planPersistentDiplomaticReaction(ctx, in, p, m.state)
		if err != nil {
			return PersistentDiplomaticPlan{}, err
		}
	}
	result.Checkpoint, err = PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		return PersistentDiplomaticPlan{}, err
	}
	return result, nil
}
