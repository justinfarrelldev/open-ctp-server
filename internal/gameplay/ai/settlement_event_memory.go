package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const SettlementEventMemoryVersion = "ctp2-observed-settlement-events-v1"

// This component binds the existing snapshot/empire state to its consumed OWN
// history cursor. A baseline is explicit; it never claims to reconstruct events
// from before activation/observation. It is not an independent mutable store.
type SettlementEventMemory struct {
	FoundingVersion  string                    `json:"founding_version,omitempty"`
	FoundingProofs   []SettlementFoundingProof `json:"founding_proofs,omitempty"`
	Schema           string                    `json:"schema"`
	State            SettlementMemory          `json:"state"`
	Cursor           CityHistoryCursor         `json:"cursor"`
	TargetSequence   int64                     `json:"target_sequence"`
	Draining         bool                      `json:"draining"`
	CityOrderVersion string                    `json:"city_order_version,omitempty"`
	CityOrder        []string                  `json:"city_order,omitempty"`
	CityOrderPage    *CityHistoryPage          `json:"city_order_page,omitempty"`
}

func validCityHistoryCursor(cursor CityHistoryCursor) bool {
	return cursor.Sequence >= 0 && cursor.ActorOrdinal >= -1 && int64(cursor.ActorOrdinal) <= math.MaxInt32 && (cursor.Sequence != 0 || cursor.ActorOrdinal == -1)
}
func compareCityHistoryCursor(left, right CityHistoryCursor) int {
	if left.Sequence < right.Sequence {
		return -1
	}
	if left.Sequence > right.Sequence {
		return 1
	}
	if left.ActorOrdinal == right.ActorOrdinal {
		return 0
	}
	if left.ActorOrdinal == -1 {
		return 1
	}
	if right.ActorOrdinal == -1 {
		return -1
	}
	if left.ActorOrdinal < right.ActorOrdinal {
		return -1
	}
	return 1
}
func validateSettlementEventMemory(ctx context.Context, memory SettlementEventMemory, expected SettlementIdentity) error {
	if err := validateSettlementCityState(ctx, memory.State, expected, memory.Draining && memory.Cursor.ActorOrdinal >= 0); err != nil {
		return err
	}
	if err := validateNativeCityOrder(ctx, memory); err != nil {
		return err
	}
	if err := validateSettlementFoundingMemory(ctx, memory); err != nil {
		return err
	}
	if memory.Schema != SettlementEventMemoryVersion || !validCityHistoryCursor(memory.Cursor) || memory.TargetSequence < memory.Cursor.Sequence {
		return fmt.Errorf("invalid settlement event memory/cursor")
	}
	complete := memory.Cursor.Sequence == memory.TargetSequence && memory.Cursor.ActorOrdinal == -1
	if memory.Draining == complete {
		return fmt.Errorf("inconsistent settlement history drain frontier")
	}
	return nil
}
func validateSettlementEventInput(ctx context.Context, input ControllerInput, memory SettlementEventMemory) error {
	identity := SettlementIdentity{GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, AIHash: input.CatalogHash}
	if err := validateSettlementEventMemory(ctx, memory, identity); err != nil {
		return err
	}
	projection := input.Projection
	if input.Version != engine.AIControllerVersion || projection.Rules == nil || projection.Rules.ContentHash != input.RulesHash || projection.Rules.CityTerritory == nil || projection.World == nil || input.EventSequence < 0 || memory.Cursor.Sequence > input.EventSequence || memory.TargetSequence > input.EventSequence || memory.State.LastRevision > projection.Revision || memory.State.LastTurn > projection.Turn {
		return fmt.Errorf("unsupported/stale settlement event input")
	}
	if memory.FoundingVersion != "" && memory.FoundingVersion != projection.Rules.FoundingHistoryVersion {
		return fmt.Errorf("founding history profile differs from current immutable pin")
	}
	world := projection.World
	grid := memory.State.Grid
	if world.Width != grid.Width || world.Height != grid.Height || world.WrapX != grid.WrapX || world.WrapY != grid.WrapY || world.MinX != memory.State.OriginX || world.MinY != memory.State.OriginY {
		return fmt.Errorf("settlement event geometry/origin mismatch")
	}
	return rules.ValidateCityTerritory(projection.Rules.CityTerritory)
}
func EncodeSettlementEventMemory(memory SettlementEventMemory) ([]byte, string, error) {
	if err := validateSettlementEventMemory(context.Background(), memory, memory.State.Identity); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(memory)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > MaxSettlementMemoryBytes {
		return nil, "", fmt.Errorf("settlement event memory exceeds bound")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
func DecodeSettlementEventMemory(ctx context.Context, raw []byte, hash string, expected SettlementIdentity) (SettlementEventMemory, error) {
	if ctx == nil {
		return SettlementEventMemory{}, fmt.Errorf("settlement events require context")
	}
	if err := ctx.Err(); err != nil {
		return SettlementEventMemory{}, err
	}
	if len(raw) == 0 || len(raw) > MaxSettlementMemoryBytes || !settlementHashValid(hash) {
		return SettlementEventMemory{}, fmt.Errorf("invalid settlement event memory bytes/digest")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash {
		return SettlementEventMemory{}, fmt.Errorf("settlement event memory digest mismatch")
	}
	var memory SettlementEventMemory
	if err := decodeStrictControllerJSON(raw, &memory); err != nil {
		return SettlementEventMemory{}, err
	}
	if err := validateSettlementEventMemory(ctx, memory, expected); err != nil {
		return SettlementEventMemory{}, err
	}
	canonical, err := json.Marshal(memory)
	if err != nil || !bytes.Equal(canonical, raw) {
		return SettlementEventMemory{}, fmt.Errorf("noncanonical settlement event memory")
	}
	return memory, nil
}
