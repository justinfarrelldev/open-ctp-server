package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// JSONB already has unique keys, but source admission also accepts typed test/
// transport bytes. Reject duplicates before a map/struct can discard evidence.
func validateLifecycleJSONKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	type frame struct {
		object, key bool
		seen        map[string]bool
	}
	var stack []frame
	for {
		t, err := d.Token()
		if err == io.EOF {
			if len(stack) != 0 {
				return fmt.Errorf("unfinished lifecycle JSON")
			}
			return nil
		}
		if err != nil {
			return err
		}
		if delim, ok := t.(json.Delim); ok && (delim == '}' || delim == ']') {
			if len(stack) == 0 {
				return fmt.Errorf("invalid lifecycle JSON nesting")
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if len(stack) > 0 {
			p := &stack[len(stack)-1]
			if p.object && p.key {
				key, ok := t.(string)
				if !ok || key != strings.ToLower(key) || p.seen[key] {
					return fmt.Errorf("duplicate/invalid lifecycle JSON key")
				}
				p.seen[key] = true
				p.key = false
				continue
			}
		}
		if delim, ok := t.(json.Delim); ok {
			switch delim {
			case '{', '[':
				if len(stack) > 0 && stack[len(stack)-1].object {
					stack[len(stack)-1].key = true
				}
				f := frame{object: delim == '{', key: delim == '{'}
				if f.object {
					f.seen = map[string]bool{}
				}
				stack = append(stack, f)
			}
		} else if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].key = true
		}
	}
}
func admitActorNativeLifecycleFact(raw []byte, actor string, ordinal, turn int) (engine.NativeLifecycleObservation, error) {
	var zero engine.NativeLifecycleObservation
	if len(raw) > engine.MaxAIPhysicalBodyBytes {
		return zero, fmt.Errorf("native lifecycle fact exceeds byte bound")
	}
	if err := validateLifecycleJSONKeys(raw); err != nil {
		return zero, err
	}
	fields, err := physicalHistoryObject(raw, "turn", "player_id", "native_identity_hash", "mutation", "kind", "own_before", "own_after", "armies_before", "armies_after")
	if err != nil {
		return zero, err
	}
	if _, global := fields["ordinal"]; global {
		return zero, fmt.Errorf("global native lifecycle ordinal crossed actor boundary")
	}
	for _, key := range []string{"own_before", "own_after"} {
		var units []json.RawMessage
		if err := json.Unmarshal(fields[key], &units); err != nil || units == nil || len(units) > 1 {
			return zero, fmt.Errorf("invalid lifecycle unit references")
		}
		for _, unit := range units {
			if _, err := physicalHistoryObject(unit, "unit_id", "tile_id", "movement", "health"); err != nil {
				return zero, err
			}
		}
	}
	var fact engine.NativeLifecycleObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return zero, err
	}
	fact.Ordinal = ordinal
	if err := engine.ValidateNativeLifecycleObservation(fact, actor, turn); err != nil {
		return zero, err
	}
	return fact, nil
}
func (g *AIGateway) NativeLifecycleObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.NativeLifecycleHistoryCursor, limit int) (ai.NativeLifecycleHistoryPage, error) {
	var current *engine.NativeLifecycleCursor
	family := actorHistoryFamily[engine.NativeLifecycleObservation]{schema: engine.NativeLifecycleJournalVersion, gap: ai.ErrNativeLifecycleHistoryGap,
		admit: func(raw []byte, actor string, ordinal, turn int) (engine.NativeLifecycleObservation, error) {
			fact, err := admitActorNativeLifecycleFact(raw, actor, ordinal, turn)
			if err != nil {
				return engine.NativeLifecycleObservation{}, err
			}
			if current == nil || fact.NativeIdentityHash != current.Baseline.NativeIdentityHash || fact.Mutation > current.LastMutation || fact.Turn < current.Baseline.BirthTurn {
				return engine.NativeLifecycleObservation{}, fmt.Errorf("native lifecycle source birth/highwater mismatch")
			}
			return fact, nil
		},
		authorize: func(state engine.State) error {
			cursor, err := engine.OwnNativeLifecycleCursor(state, playerID)
			if err != nil || cursor == nil {
				return commandError(422, "native lifecycle history requires actual fresh baseline")
			}
			current = cursor
			return nil
		},
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.NativeLifecycleWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
	result, err := readActorHistory(ctx, g, gameID, playerID, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, family)
	if err != nil {
		return ai.NativeLifecycleHistoryPage{}, err
	}
	page := ai.NativeLifecycleHistoryPage{Schema: ai.NativeLifecycleHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.NativeLifecycleHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Mutations: []ai.NativeLifecycleHistoryEntry{}}
	for _, entry := range result.Entries {
		if current == nil || entry.Sequence <= current.Baseline.BirthSequence || entry.Revision <= current.Baseline.BirthRevision {
			return ai.NativeLifecycleHistoryPage{}, fmt.Errorf("native lifecycle callback predates actual baseline")
		}
		page.Mutations = append(page.Mutations, ai.NativeLifecycleHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
