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

func physicalHistoryObject(raw []byte, required ...string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("invalid owned physical body object")
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return nil, fmt.Errorf("missing physical history field %s", key)
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("null physical history field")
		}
	}
	return fields, nil
}
func admitActorPhysicalBodyFact(raw []byte, actor string, ordinal, turn int) (engine.AIPhysicalBodyObservation, error) {
	var zero engine.AIPhysicalBodyObservation
	if len(raw) > engine.MaxAIPhysicalBodyBytes {
		return zero, fmt.Errorf("owned physical body exceeds byte bound")
	}
	if err := validateLifecycleJSONKeys(raw); err != nil {
		return zero, err
	}
	fields, err := physicalHistoryObject(raw, "turn", "player_id", "command_id", "command_type", "event_type", "command_payload", "own_before", "own_after")
	if err != nil {
		return zero, err
	}
	if _, global := fields["ordinal"]; global {
		return zero, fmt.Errorf("global physical body ordinal crossed actor boundary")
	}
	for _, key := range []string{"own_before", "own_after"} {
		var units []json.RawMessage
		if err := json.Unmarshal(fields[key], &units); err != nil || units == nil || len(units) > engine.MaxAIPhysicalBodyUnits {
			return zero, fmt.Errorf("invalid own physical body reference array")
		}
		for _, unit := range units {
			if _, err := physicalHistoryObject(unit, "unit_id", "tile_id", "movement", "health"); err != nil {
				return zero, err
			}
		}
	}
	var fact engine.AIPhysicalBodyObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return zero, err
	}
	fact.Ordinal = ordinal
	if err := engine.ValidateAIPhysicalBodyObservation(fact, actor, turn); err != nil {
		return zero, err
	}
	normalized, _, err := engine.NormalizePhysicalCommandExecution(fact.CommandType, fact.CommandPayload, fact.ExecutionVersion)
	if err != nil {
		return zero, err
	}
	fact.CommandPayload = normalized
	return fact, nil
}

// PhysicalBodyObservationHistory proves actual admitted ordinary bodies only.
// It neither completes native goals nor authenticates caller-owned private work;
// the locked parent gateway must bind each retained per-task fact to these rows.
func (g *AIGateway) PhysicalBodyObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.PhysicalBodyHistoryCursor, limit int) (ai.PhysicalBodyHistoryPage, error) {
	var lifecycle *engine.NativeLifecycleCursor
	family := actorHistoryFamily[engine.AIPhysicalBodyObservation]{schema: engine.AIPhysicalBodyObservationVersion, gap: ai.ErrPhysicalBodyHistoryGap,
		admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIPhysicalBodyObservation, error) {
			fact, err := admitActorPhysicalBodyFact(raw, actor, ordinal, turn)
			if err != nil {
				return engine.AIPhysicalBodyObservation{}, err
			}
			if lifecycle == nil {
				if fact.Lifecycle != nil {
					return engine.AIPhysicalBodyObservation{}, fmt.Errorf("physical body span without actual lifecycle profile")
				}
			} else if fact.Lifecycle == nil || fact.Lifecycle.NativeIdentityHash != lifecycle.Baseline.NativeIdentityHash || fact.Lifecycle.AfterMutation > lifecycle.LastMutation || fact.Turn < lifecycle.Baseline.BirthTurn {
				return engine.AIPhysicalBodyObservation{}, fmt.Errorf("physical body lifecycle birth/highwater mismatch")
			}
			return fact, nil
		},
		authorize: func(state engine.State) error {
			if state.AIControl == nil || state.AIControl.PhysicalBodyHistoryVersion != engine.AIPhysicalBodyObservationVersion || state.AIControl.EvidenceVerificationVersion != engine.AIEvidenceVerificationVersion {
				return commandError(422, "physical body history requires explicit strict body profile")
			}
			var err error
			lifecycle, err = engine.OwnNativeLifecycleCursor(state, playerID)
			return err
		},
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIPhysicalBodyWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
	result, err := readActorHistory(ctx, g, gameID, playerID, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, family)
	if err != nil {
		return ai.PhysicalBodyHistoryPage{}, err
	}
	page := ai.PhysicalBodyHistoryPage{Schema: ai.PhysicalBodyHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.PhysicalBodyHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Bodies: []ai.PhysicalBodyHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Bodies = append(page.Bodies, ai.PhysicalBodyHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
