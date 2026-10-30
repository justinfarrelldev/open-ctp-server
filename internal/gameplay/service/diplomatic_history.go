package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func admitActorDiplomaticFact(raw []byte, actor string, ordinal, turn int) (engine.AIDiplomaticObservation, error) {
	return admitDiplomaticFact(raw, actor, ordinal, turn, engine.ValidateAIDiplomaticObservation)
}
func admitDiplomaticFact(raw []byte, actor string, ordinal, turn int, validate func(engine.AIDiplomaticObservation, string, int) error) (engine.AIDiplomaticObservation, error) {
	var zero engine.AIDiplomaticObservation
	d := json.NewDecoder(bytes.NewReader(raw))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return zero, fmt.Errorf("invalid diplomatic fact")
	}
	fields := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return zero, err
		}
		k, ok := key.(string)
		if !ok || fields[k] {
			return zero, fmt.Errorf("duplicate diplomatic field")
		}
		fields[k] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return zero, err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return zero, fmt.Errorf("null diplomatic field")
		}
	}
	if _, err := d.Token(); err != nil {
		return zero, err
	}
	for _, key := range []string{"player_id", "turn", "kind", "from_player_id", "to_player_id", "proposal_id", "term", "advance_id", "created_turn", "accept"} {
		if !fields[key] {
			return zero, fmt.Errorf("missing diplomatic field %s", key)
		}
	}
	if fields["ordinal"] {
		return zero, fmt.Errorf("global diplomatic ordinal crossed owner boundary")
	}
	if fields["evidence"] {
		var object map[string]json.RawMessage
		_ = json.Unmarshal(raw, &object)
		var evidence map[string]json.RawMessage
		if err := json.Unmarshal(object["evidence"], &evidence); err != nil || len(evidence) != 3 {
			return zero, fmt.Errorf("invalid diplomatic pair evidence shape")
		}
		for _, key := range []string{"war", "peace", "trade"} {
			value, present := evidence[key]
			if !present || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return zero, fmt.Errorf("missing diplomatic pair evidence field")
			}
		}
	}
	var f engine.AIDiplomaticObservation
	if err := decodeCityHistoryJSON(raw, &f); err != nil {
		return zero, err
	}
	if err := validate(f, actor, turn); err != nil {
		return zero, err
	}
	f.Ordinal = ordinal
	return f, nil
}
func (g *AIGateway) diplomaticHistoryFamily() actorHistoryFamily[engine.AIDiplomaticObservation] {
	return actorHistoryFamily[engine.AIDiplomaticObservation]{schema: engine.AIDiplomaticObservationVersion, authorize: func(state engine.State) error {
		if state.AIControl == nil || state.AIControl.DiplomaticHistoryVersion != engine.AIDiplomaticObservationVersion {
			return fmt.Errorf("diplomatic history baseline unknown")
		}
		return nil
	}, gap: ai.ErrDiplomaticHistoryGap, admit: admitActorDiplomaticFact,
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIDiplomaticWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
}
func (g *AIGateway) DiplomaticObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.DiplomaticHistoryCursor, limit int) (ai.DiplomaticHistoryPage, error) {
	result, err := readActorHistory(ctx, g, gameID, playerID, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, g.diplomaticHistoryFamily())
	if err != nil {
		return ai.DiplomaticHistoryPage{}, err
	}
	page := ai.DiplomaticHistoryPage{Schema: ai.DiplomaticHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.DiplomaticHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Diplomacy: []ai.DiplomaticHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Diplomacy = append(page.Diplomacy, ai.DiplomaticHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
