package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const GoalMemoryVersion = "ctp2-observed-goal-memory-v1"
const MaxGoalMemoryBytes = 8 << 20
const MaxPersistentGoals = 1 << 16

type GoalTargetReference struct {
	Kind          retail.MapGoalTargetKind `json:"kind"`
	PositionKnown bool                     `json:"position_known"`
	X             int                      `json:"x"`
	Y             int                      `json:"y"`
	CityID        string                   `json:"city_id,omitempty"`
	ArmyID        string                   `json:"army_id,omitempty"`
	UnitID        string                   `json:"unit_id,omitempty"`
	BasedOnMemory bool                     `json:"based_on_memory,omitempty"`
}
type GoalInstance struct {
	ID           string              `json:"id"`
	DefinitionID string              `json:"definition_id"`
	TypeOrder    uint32              `json:"type_order"`
	Sequence     uint64              `json:"sequence"`
	Target       GoalTargetReference `json:"target"`
}

// GoalMemory stores source live lists and the distinct new-goal callback queue.
// It is actor/pin-bound component data, not independent mutable game authority.
// IDs use explicit creation sequence (AI-009), never pointer/compiler ordering.
type GoalMemory struct {
	Schema       string                    `json:"schema"`
	Identity     ControllerIdentity        `json:"identity"`
	Grid         retail.AnalysisGridConfig `json:"grid"`
	OriginX      int                       `json:"origin_x"`
	OriginY      int                       `json:"origin_y"`
	LastRevision int64                     `json:"last_revision"`
	LastTurn     int                       `json:"last_turn"`
	LastSequence uint64                    `json:"last_sequence"`
	Live         []GoalInstance            `json:"live,omitempty"`
	Pending      []GoalInstance            `json:"pending,omitempty"`
}

func goalInstanceID(sequence uint64) string { return "retail-goal-" + strconv.FormatUint(sequence, 10) }
func goalMemoryPolicy(policies *OriginalGoalPolicies, id string) (OriginalGoalPolicy, bool) {
	if policies == nil {
		return OriginalGoalPolicy{}, false
	}
	index, known := policies.byID[strings.ToLower(id)]
	if !known {
		return OriginalGoalPolicy{}, false
	}
	return policies.goals[index], true
}
func validateGoalTarget(target GoalTargetReference, definition OriginalGoalPolicy, grid retail.AnalysisGridConfig) error {
	if !target.PositionKnown || target.X < 0 || target.Y < 0 || target.X >= grid.Width || target.Y >= grid.Height || target.CityID != "" || target.ArmyID != "" || target.UnitID != "" {
		return fmt.Errorf("unsupported/missing/inconsistent map goal target reference")
	}
	var needed retail.GoalTargetType
	switch target.Kind {
	case retail.MapGoalSettle:
		needed = retail.GoalTargetSettleLand | retail.GoalTargetSettleSea
	case retail.MapGoalExplore:
		needed = retail.GoalTargetUnexplored
	case retail.MapGoalChoke:
		needed = retail.GoalTargetChokePoint
	case retail.MapGoalHut:
		needed = retail.GoalTargetGoodyHut
	default:
		return fmt.Errorf("unsupported goal target family")
	}
	if definition.Targets&needed == 0 {
		return fmt.Errorf("goal target family does not match pinned definition")
	}
	return nil
}
func validateGoalMemory(ctx context.Context, memory GoalMemory, expected ControllerIdentity, policies *OriginalGoalPolicies) error {
	if ctx == nil {
		return fmt.Errorf("goal memory requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateControllerIdentity(expected); err != nil {
		return err
	}
	if memory.Schema != GoalMemoryVersion || memory.Identity != expected || policies == nil || policies.RulesHash() != expected.RulesHash || policies.CatalogHash() != expected.AIHash || memory.LastRevision < 0 || memory.LastTurn < 0 || len(memory.Live) > MaxPersistentGoals || len(memory.Pending) > MaxPersistentGoals-len(memory.Live) {
		return fmt.Errorf("unsupported/foreign/unbounded goal memory")
	}
	grid := memory.Grid
	if grid.Resolution != 1 || grid.Width <= 0 || grid.Height <= 0 || grid.Width > retail.MaxAnalysisGridCells/grid.Height {
		return fmt.Errorf("invalid goal memory pinned geometry")
	}
	liveSettlements := make(map[settlementGoalIdentity]bool)
	seen := make(map[string]bool, len(memory.Live)+len(memory.Pending))
	sequences := make(map[uint64]bool, len(memory.Live)+len(memory.Pending))
	maxLive := uint64(0)
	previousPending := uint64(0)
	previousType := uint32(0)
	for collection, goals := range [][]GoalInstance{memory.Live, memory.Pending} {
		for index, goal := range goals {
			if err := ctx.Err(); err != nil {
				return err
			}
			definition, known := goalMemoryPolicy(policies, goal.DefinitionID)
			if !known || goal.DefinitionID != definition.ID || goal.TypeOrder != definition.Ordinal || goal.Sequence == 0 || goal.Sequence > memory.LastSequence || goal.ID != goalInstanceID(goal.Sequence) || seen[goal.ID] || sequences[goal.Sequence] {
				return fmt.Errorf("invalid/duplicate/unbound persistent goal identity")
			}
			seen[goal.ID] = true
			sequences[goal.Sequence] = true
			if err := validateGoalTarget(goal.Target, definition, grid); err != nil {
				return err
			}
			if collection == 0 {
				if definition.Targets&(retail.GoalTargetSettleLand|retail.GoalTargetSettleSea) != 0 {
					key := sourceSettlementGoalIdentity(goal)
					if liveSettlements[key] {
						return fmt.Errorf("duplicate native live settlement target")
					}
					liveSettlements[key] = true
				}
				if index > 0 && goal.TypeOrder < previousType {
					return fmt.Errorf("live goal type lists are unordered")
				}
				previousType = goal.TypeOrder
				maxLive = max(maxLive, goal.Sequence)
			} else {
				if goal.Sequence <= maxLive || goal.Sequence <= previousPending {
					return fmt.Errorf("pending callback creation order is stale")
				}
				previousPending = goal.Sequence
			}
		}
	}
	return nil
}
func validateGoalMemoryInput(ctx context.Context, input ControllerInput, memory GoalMemory, policies *OriginalGoalPolicies) error {
	if err := validateGoalMemory(ctx, memory, input.Identity(), policies); err != nil {
		return err
	}
	world := input.Projection.World
	if input.Version != engine.AIControllerVersion || input.Projection.Rules == nil || input.Projection.Rules.ContentHash != input.RulesHash || world == nil || memory.LastRevision > input.Projection.Revision || memory.LastTurn > input.Projection.Turn {
		return fmt.Errorf("unsupported/stale goal memory input")
	}
	if world.Width != memory.Grid.Width || world.Height != memory.Grid.Height || world.WrapX != memory.Grid.WrapX || world.WrapY != memory.Grid.WrapY || world.MinX != memory.OriginX || world.MinY != memory.OriginY {
		return fmt.Errorf("goal memory world geometry/origin changed")
	}
	return nil
}
func EncodeGoalMemory(memory GoalMemory, policies *OriginalGoalPolicies) ([]byte, string, error) {
	if err := validateGoalMemory(context.Background(), memory, memory.Identity, policies); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(memory)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > MaxGoalMemoryBytes {
		return nil, "", fmt.Errorf("goal memory exceeds byte bound")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
func DecodeGoalMemory(ctx context.Context, raw []byte, hash string, expected ControllerIdentity, policies *OriginalGoalPolicies) (GoalMemory, error) {
	if ctx == nil {
		return GoalMemory{}, fmt.Errorf("goal memory requires context")
	}
	if err := ctx.Err(); err != nil {
		return GoalMemory{}, err
	}
	if len(raw) == 0 || len(raw) > MaxGoalMemoryBytes || !controllerHashValid(hash) {
		return GoalMemory{}, fmt.Errorf("invalid goal memory bytes/digest")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash {
		return GoalMemory{}, fmt.Errorf("goal memory digest mismatch")
	}
	var memory GoalMemory
	if err := decodeStrictControllerJSON(raw, &memory); err != nil {
		return GoalMemory{}, err
	}
	if err := validateGoalMemory(ctx, memory, expected, policies); err != nil {
		return GoalMemory{}, err
	}
	canonical, err := json.Marshal(memory)
	if err != nil || !bytes.Equal(canonical, raw) {
		return GoalMemory{}, fmt.Errorf("noncanonical goal memory")
	}
	return memory, nil
}
