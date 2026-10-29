package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const settlementHistoryWorkKey = "settlement_history"

type settlementHistoryEnvelope struct {
	Data   []byte `json:"data"`
	SHA256 string `json:"sha256"`
}

func settlementWorkRoot(ctx context.Context, input ControllerInput) (map[string]json.RawMessage, error) {
	if ctx == nil {
		return nil, fmt.Errorf("settlement checkpoint requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	identity := SettlementIdentity{GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, AIHash: input.CatalogHash}
	if err := validateSettlementIdentity(identity); err != nil {
		return nil, err
	}
	if input.Version != engine.AIControllerVersion {
		return nil, fmt.Errorf("unsupported settlement checkpoint controller")
	}
	schema, _ := json.Marshal(engine.AIControllerVersion)
	if input.Work == nil {
		return map[string]json.RawMessage{"schema": schema}, nil
	}
	work := input.Work
	if work.PlayerID != identity.PlayerID || work.Turn > input.Projection.Turn {
		return nil, fmt.Errorf("foreign/future settlement checkpoint work")
	}
	checked, err := engine.NewAIPlayerWork(work.PlayerID, work.Turn, work.Sequence, work.Data)
	if err != nil || checked.ContentHash != work.ContentHash {
		return nil, fmt.Errorf("invalid private work bytes/digest")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(work.Data, &root); err != nil {
		return nil, err
	}
	return root, nil
}
func settlementHistoryFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*SettlementEventMemory, error) {
	raw, present := root[settlementHistoryWorkKey]
	if !present {
		return nil, nil
	}
	var envelope settlementHistoryEnvelope
	if err := decodeStrictSettlementJSON(raw, &envelope); err != nil {
		return nil, err
	}
	identity := SettlementIdentity{GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, AIHash: input.CatalogHash}
	memory, err := DecodeSettlementEventMemory(ctx, envelope.Data, envelope.SHA256, identity)
	if err != nil {
		return nil, err
	}
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return nil, err
	}
	return &memory, nil
}

// SettlementHistoryFromWork exposes only this actor's admitted component, not a
// second store. Whole-driver phases/other typed component validation are separate.
func SettlementHistoryFromWork(ctx context.Context, input ControllerInput) (*SettlementEventMemory, error) {
	root, err := settlementWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return settlementHistoryFromRoot(ctx, input, root)
}

// PrepareSettlementHistoryCheckpoint preserves all other canonical work fields
// and exact number lexemes. The returned CAS is applied ONLY when the caller's
// next ordinary AI command is accepted; preparing it has no authority or RNG.
func PrepareSettlementHistoryCheckpoint(ctx context.Context, input ControllerInput, memory SettlementEventMemory) (*engine.AIWorkTransition, error) {
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return nil, err
	}
	root, err := settlementWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	previous, err := settlementHistoryFromRoot(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if previous == nil {
		if memory.Draining || memory.Cursor.Sequence != input.EventSequence || memory.Cursor.ActorOrdinal != -1 {
			return nil, fmt.Errorf("initial settlement checkpoint must establish this snapshot baseline")
		}
	} else {
		if compareCityHistoryCursor(memory.Cursor, previous.Cursor) < 0 || memory.State.LastRevision < previous.State.LastRevision || memory.State.LastTurn < previous.State.LastTurn {
			return nil, fmt.Errorf("settlement checkpoint progress cannot rewind")
		}
		oldBounds, err := retail.RestoreEmpireBounds(previous.State.Bounds)
		if err != nil {
			return nil, err
		}
		newBounds, err := retail.RestoreEmpireBounds(memory.State.Bounds)
		if err != nil {
			return nil, err
		}
		if oldBounds != nil {
			if newBounds == nil {
				return nil, fmt.Errorf("settlement checkpoint cannot discard historical bounds")
			}
			union, err := newBounds.Union(oldBounds)
			if err != nil || union.Checkpoint() != newBounds.Checkpoint() {
				return nil, fmt.Errorf("settlement checkpoint cannot contract historical bounds")
			}
		}
	}
	if !memory.Draining && memory.Cursor.Sequence == input.EventSequence {
		if err := reconcileSettlementSnapshot(ctx, input, memory.State); err != nil {
			return nil, err
		}
	}
	data, hash, err := EncodeSettlementEventMemory(memory)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(settlementHistoryEnvelope{Data: data, SHA256: hash})
	if err != nil {
		return nil, err
	}
	root[settlementHistoryWorkKey] = encoded
	raw, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	transition := &engine.AIWorkTransition{}
	if input.Work != nil {
		if input.Work.Sequence == math.MaxUint64 {
			return nil, fmt.Errorf("private work sequence exhausted")
		}
		transition.ExpectedSequence = input.Work.Sequence
		transition.ExpectedHash = input.Work.ContentHash
	}
	transition.Next, err = engine.NewAIPlayerWork(input.Projection.ViewerPlayerID, input.Projection.Turn, transition.ExpectedSequence+1, raw)
	if err != nil {
		return nil, err
	}
	return transition, nil
}
