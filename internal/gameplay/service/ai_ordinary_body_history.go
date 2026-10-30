package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func normalizeOrdinaryBodyPayload(kind string, raw json.RawMessage) (json.RawMessage, error) {
	var field string
	switch kind {
	case engine.CommandSetGovernment:
		field = "government_id"
	case engine.CommandSetPublicWorksRate:
		field = "public_works_percent"
	case engine.CommandSetScienceRate:
		field = "science_percent"
	case engine.CommandSetResearch:
		field = "advance_id"
	case engine.CommandSetReadiness:
		field = "readiness"
	default:
		return nil, fmt.Errorf("unsupported ordinary body command")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil || len(fields) != 1 || fields[field] == nil || bytes.Equal(bytes.TrimSpace(fields[field]), []byte("null")) {
		return nil, fmt.Errorf("invalid ordinary body payload shape")
	}
	if kind == engine.CommandSetScienceRate || kind == engine.CommandSetPublicWorksRate {
		var rate int
		if err := json.Unmarshal(fields[field], &rate); err != nil || rate < 0 || rate > 100 {
			return nil, fmt.Errorf("invalid ordinary fiscal body rate")
		}
	} else {
		var value string
		if err := json.Unmarshal(fields[field], &value); err != nil || strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("invalid ordinary body reference")
		}
		if kind == engine.CommandSetReadiness && value != "peace" && value != "alert" && value != "war" {
			return nil, fmt.Errorf("invalid ordinary body readiness")
		}
	}
	// The admitted values are bounded integers or strings: canonicalization
	// cannot lose numerical precision and JSONB whitespace is not identity.
	return json.Marshal(fields)
}

func admitActorOrdinaryBodyFact(raw json.RawMessage, actor string, ordinal, turn int) (engine.AIOrdinaryBodyObservation, error) {
	var zero engine.AIOrdinaryBodyObservation
	if len(raw) > 64<<10 {
		return zero, fmt.Errorf("ordinary body fact exceeds bound")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return zero, fmt.Errorf("invalid ordinary body fact")
	}
	if _, exists := fields["ordinal"]; exists {
		return zero, fmt.Errorf("global ordinary body ordinal crossed actor boundary")
	}
	for _, field := range []string{"turn", "player_id", "command_id", "command_type", "event_type", "command_payload", "body_payload"} {
		value, exists := fields[field]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return zero, fmt.Errorf("missing/null ordinary body field %s", field)
		}
	}
	var fact engine.AIOrdinaryBodyObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return zero, err
	}
	if fact.PlayerID != actor || fact.Turn < 1 || fact.Turn > turn || strings.TrimSpace(fact.CommandID) == "" || engine.OrdinaryBodyEventType(fact.CommandType) == "" || fact.EventType != engine.OrdinaryBodyEventType(fact.CommandType) {
		return zero, fmt.Errorf("foreign/unsupported ordinary body history")
	}
	request, err := normalizeOrdinaryBodyPayload(fact.CommandType, fact.CommandPayload)
	if err != nil {
		return zero, err
	}
	body, err := normalizeOrdinaryBodyPayload(fact.CommandType, fact.BodyPayload)
	if err != nil {
		return zero, err
	}
	if !bytes.Equal(request, body) {
		return zero, fmt.Errorf("ordinary body request/result substitution")
	}
	fact.CommandPayload = request
	fact.BodyPayload = body
	fact.Ordinal = ordinal
	return fact, nil
}

func (g *AIGateway) ordinaryBodyHistoryFamily() actorHistoryFamily[engine.AIOrdinaryBodyObservation] {
	return actorHistoryFamily[engine.AIOrdinaryBodyObservation]{schema: engine.AIOrdinaryBodyObservationVersion, gap: ai.ErrOrdinaryBodyHistoryGap,
		authorize: func(state engine.State) error {
			if state.AIControl == nil || state.AIControl.OrdinaryBodyHistoryVersion != engine.AIOrdinaryBodyObservationVersion {
				return commandError(422, "ordinary body history baseline unavailable")
			}
			return nil
		},
		admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIOrdinaryBodyObservation, error) {
			return admitActorOrdinaryBodyFact(raw, actor, ordinal, turn)
		},
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIOrdinaryBodyWindow(ctx, id, actor, start, end, seq, ord, bound)
		},
	}
}

// OrdinaryBodyObservationHistory is an owner-only bounded read, never a source
// of mechanics authority. Missing old history cannot be reconstructed from a
// current scalar value or from acceptance of a queued proposal.
func (g *AIGateway) OrdinaryBodyObservationHistory(ctx context.Context, id int64, actor string, through int64, after ai.OrdinaryBodyHistoryCursor, limit int) (ai.OrdinaryBodyHistoryPage, error) {
	result, err := readActorHistory(ctx, g, id, actor, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, g.ordinaryBodyHistoryFamily())
	if err != nil {
		return ai.OrdinaryBodyHistoryPage{}, err
	}
	page := ai.OrdinaryBodyHistoryPage{Schema: ai.OrdinaryBodyHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.OrdinaryBodyHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Bodies: []ai.OrdinaryBodyHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Bodies = append(page.Bodies, ai.OrdinaryBodyHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
