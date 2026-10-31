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

func admitActorRejectionFact(raw []byte, actor string, ordinal, turn int) (engine.AIRejectionObservation, error) {
	var zero engine.AIRejectionObservation
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return zero, fmt.Errorf("invalid owned rejection object")
	}
	if _, global := fields["ordinal"]; global {
		return zero, fmt.Errorf("global rejection ordinal crossed actor boundary")
	}
	required := func(object map[string]json.RawMessage, keys ...string) bool {
		for _, key := range keys {
			value, ok := object[key]
			if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return false
			}
		}
		for _, value := range object {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return false
			}
		}
		return true
	}
	if !required(fields, "player_id", "command_type", "notification") {
		return zero, fmt.Errorf("missing/null owned rejection fields")
	}
	var noticeFields map[string]json.RawMessage
	if err := json.Unmarshal(fields["notification"], &noticeFields); err != nil || noticeFields == nil || !required(noticeFields, "id", "player_id", "kind", "turn", "command_id") {
		return zero, fmt.Errorf("missing/null owned rejection authority")
	}
	var fact engine.AIRejectionObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return zero, err
	}
	fact.Ordinal = ordinal
	if err := engine.ValidateAIRejectionObservation(fact, actor, turn); err != nil {
		return zero, err
	}
	if fact.CommandPayload != nil {
		payload, err := engine.NormalizeAIEvidencePayload(fact.CommandType, fact.CommandPayload)
		if err != nil {
			return zero, err
		}
		fact.CommandPayload = payload
	}
	return fact, nil
}

// RejectionObservationHistory reads positive failed-body evidence independently
// of presentation retention. Missing facts never constitute a failed command.
func (g *AIGateway) RejectionObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.RejectionHistoryCursor, limit int) (ai.RejectionHistoryPage, error) {
	// Method values on the store are safe only after the normal gateway read has
	// verified initialization; defer dereferencing it until the window is needed.
	physicalProfile := ""
	family := actorHistoryFamily[engine.AIRejectionObservation]{schema: engine.AIRejectionObservationVersion, gap: ai.ErrRejectionHistoryGap,
		authorize: func(state engine.State) error {
			physicalProfile = state.AIControl.PhysicalBodyHistoryVersion
			return nil
		},
		admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIRejectionObservation, error) {
			fact, err := admitActorRejectionFact(raw, actor, ordinal, turn)
			if err != nil {
				return engine.AIRejectionObservation{}, err
			}
			if fact.PhysicalBodyRequest != nil && physicalProfile != engine.AIPhysicalBodyObservationVersion {
				return engine.AIRejectionObservation{}, fmt.Errorf("unbound physical rejected body history profile")
			}
			return fact, nil
		},
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIRejectionWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
	result, err := readActorHistory(ctx, g, gameID, playerID, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, family)
	if err != nil {
		return ai.RejectionHistoryPage{}, err
	}
	page := ai.RejectionHistoryPage{Schema: ai.RejectionHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.RejectionHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Rejections: []ai.RejectionHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Rejections = append(page.Rejections, ai.RejectionHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
