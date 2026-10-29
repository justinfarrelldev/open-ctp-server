package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const ownedRallyPassWorkKey = "rally_pass"
const ownedRallyPassWorkVersion = "ctp2-observed-rally-pass-work-v1"
const MaxOwnedRallyPassWorkBytes = 4 << 20

type ownedRallyPassWork struct {
	Schema     string             `json:"schema"`
	Identity   ControllerIdentity `json:"identity"`
	Generation uint64             `json:"generation"`
	Pass       *OwnedRallyPass    `json:"pass,omitempty"`
}

func rallyPhysicalKey(id string) bool {
	return strings.HasPrefix(id, "army:") && ownObservationID(strings.TrimPrefix(id, "army:")) || strings.HasPrefix(id, "unit:") && ownObservationID(strings.TrimPrefix(id, "unit:"))
}
func validateOwnedRallyPass(ctx context.Context, input ControllerInput, p OwnedRallyPass) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	world := input.Projection.World
	if p.Schema != OwnedRallyPassVersion || p.Identity != input.Identity() || p.Generation == 0 || !ownObservationID(p.TaskID) || len(p.TaskID) > 192 || !ownObservationID(p.TargetTileID) || p.CreatedRevision < 0 || p.CreatedRevision > input.Projection.Revision || p.CreatedTurn < 0 || p.CreatedTurn > input.Projection.Turn || world == nil || p.Protocol.Grid != (retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: 1, WrapX: world.WrapX, WrapY: world.WrapY}) || p.Protocol.LastRevision < p.CreatedRevision || p.Protocol.LastRevision > input.Projection.Revision || len(p.OriginalSlots) < 1 || len(p.Slots) != len(p.OriginalSlots) || len(p.Slots) != len(p.Protocol.SourceIDs) || len(p.Slots) > retail.MaxRallyPassAgents || p.Move != nil && p.Group != nil {
		return fmt.Errorf("invalid/foreign owned rally pass header/geometry/bodies")
	}
	if p.ExecutionVersion != "" && p.ExecutionVersion != OwnedRallyExecutionVersion || p.ExecutionVersion == "" && len(p.Attempts) != 0 || len(p.Attempts) > 3*len(p.Slots) {
		return fmt.Errorf("invalid source rally execution version/attempt history")
	}
	originalUnits := make(map[string]bool)
	logical := make(map[string]bool)
	for i, slot := range p.OriginalSlots {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !rallyPhysicalKey(slot.ID) || slot.ID != slot.AgentID || slot.Absorbed || len(slot.UnitIDs) < 1 || len(slot.UnitIDs) > 12 || logical[slot.ID] || p.Slots[i].ID != slot.ID || p.Protocol.SourceIDs[i] != slot.ID {
			return fmt.Errorf("invalid original owned rally source slot")
		}
		if p.ExecutionVersion == "" && slot.Disabled {
			return fmt.Errorf("legacy rally work cannot acquire invented execution flags")
		}
		logical[slot.ID] = true
		for _, id := range slot.UnitIDs {
			if !ownObservationID(id) || originalUnits[id] {
				return fmt.Errorf("duplicate/invalid original owned rally unit")
			}
			originalUnits[id] = true
		}
	}
	liveUnits := make(map[string]bool)
	aliases := make(map[string]bool)
	for _, slot := range p.Slots {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !rallyPhysicalKey(slot.AgentID) || len(slot.UnitIDs) < 1 || len(slot.UnitIDs) > 12 {
			return fmt.Errorf("invalid owned rally physical slot")
		}
		local := make(map[string]bool)
		if !slot.Absorbed {
			if aliases[slot.AgentID] {
				return fmt.Errorf("owned rally slots share physical alias")
			}
			aliases[slot.AgentID] = true
		}
		for _, id := range slot.UnitIDs {
			if !originalUnits[id] || local[id] || !slot.Absorbed && liveUnits[id] {
				return fmt.Errorf("owned rally slot acquired/duplicated original members")
			}
			local[id] = true
			if !slot.Absorbed {
				liveUnits[id] = true
			}
		}
	}
	if _, err := ownedRallyProtocol(ctx, input, p); err != nil {
		return err
	}
	if err := validateOwnedRallySlotHistory(ctx, input, p); err != nil {
		return err
	}
	pending := p.Protocol.Pending
	if p.Group != nil {
		if err := validateOwnedRallyGroup(ctx, input, *p.Group); err != nil {
			return err
		}
		if pending == nil || pending.Kind != retail.RallyGroup || p.Group.TaskID != pending.ID {
			return fmt.Errorf("nested rally grouping lost source action identity")
		}
		target, source := rallyPassSlotIndex(&p, pending.ActorID), rallyPassSlotIndex(&p, pending.OtherID)
		if target < 0 || source < 0 || p.Group.TargetAgentID != p.Slots[target].AgentID || p.Group.SourceAgentID != p.Slots[source].AgentID {
			return fmt.Errorf("nested rally group physical alias rebound")
		}
		for _, members := range [][]string{p.Group.TargetUnits, p.Group.Transfers, p.Group.SourceRemainder} {
			for _, id := range members {
				if !originalUnits[id] {
					return fmt.Errorf("nested rally group acquired unreserved unit")
				}
			}
		}
	}
	if p.Move != nil {
		move := p.Move
		if pending == nil || pending.Kind == retail.RallyGroup || move.ActionID != pending.ID || move.Revision < p.CreatedRevision || move.Revision > input.Projection.Revision || !ownObservationID(move.TargetTileID) || len(move.UnitIDs) < 1 || len(move.UnitIDs) > 12 {
			return fmt.Errorf("invalid/unbound owned rally movement proof")
		}
		source := rallyPassSlotIndex(&p, pending.ActorID)
		if source < 0 {
			return fmt.Errorf("rally movement actor disappeared")
		}
		allowed := make(map[string]bool)
		for _, id := range p.Slots[source].UnitIDs {
			allowed[id] = true
		}
		seen := make(map[string]bool)
		for _, id := range move.UnitIDs {
			if !allowed[id] || seen[id] {
				return fmt.Errorf("owned rally movement units rebound")
			}
			seen[id] = true
		}
		if move.Garrison != nil && (move.Garrison.Identity != input.Identity() || move.Garrison.Revision != move.Revision || move.Garrison.Turn > input.Projection.Turn) {
			return fmt.Errorf("foreign/late owned rally garrison proof")
		}
	}
	return ctx.Err()
}
func readOwnedRallyPassWork(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (ownedRallyPassWork, error) {
	work := ownedRallyPassWork{Schema: ownedRallyPassWorkVersion, Identity: input.Identity()}
	raw, present := root[ownedRallyPassWorkKey]
	if !present {
		return work, nil
	}
	if err := decodeCanonicalControllerEnvelope(ctx, raw, MaxOwnedRallyPassWorkBytes, &work); err != nil {
		return work, err
	}
	if work.Schema != ownedRallyPassWorkVersion || work.Identity != input.Identity() {
		return work, fmt.Errorf("foreign/unsupported owned rally pass work")
	}
	if work.Pass != nil {
		if work.Pass.Generation != work.Generation {
			return work, fmt.Errorf("owned rally pass generation mismatch")
		}
		if err := validateOwnedRallyPass(ctx, input, *work.Pass); err != nil {
			return work, err
		}
		if err := validateControllerComponentTurn(input, work.Pass.CreatedTurn); err != nil {
			return work, err
		}
	}
	return work, ctx.Err()
}
func ownedRallyPassFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*OwnedRallyPass, error) {
	work, err := readOwnedRallyPassWork(ctx, input, root)
	return work.Pass, err
}
func OwnedRallyPassFromWork(ctx context.Context, input ControllerInput) (*OwnedRallyPass, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return ownedRallyPassFromRoot(ctx, input, root)
}
func sameRallyPass(a, b *OwnedRallyPass) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	return err == nil && bytes.Equal(left, right)
}

// No opaque digest can authorize slot aliases, dead markers, action completion
// or a body birth. Recompute changed drafts through the SAME observed source
// coordinator; untouched state may accompany another legitimate ordinary action.
func PrepareOwnedRallyPassCheckpoint(ctx context.Context, input ControllerInput, next *OwnedRallyPass) (*engine.AIWorkTransition, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	work, err := readOwnedRallyPassWork(ctx, input, root)
	if err != nil {
		return nil, err
	}
	previous := work.Pass
	if next == nil {
		if previous == nil {
			return nil, nil
		}
		if !previous.Protocol.Done {
			step, err := NextOwnedRallyPassCommand(ctx, input, *previous, nil)
			if err != nil {
				return nil, err
			}
			if !step.Known || step.Next == nil || !step.Next.Protocol.Done {
				return nil, fmt.Errorf("owned rally pass cannot clear before physical body/source termination")
			}
		}
	} else {
		if err := validateOwnedRallyPass(ctx, input, *next); err != nil {
			return nil, err
		}
		var garrison *OwnedCityGarrison
		if next.Move != nil && next.Move.Revision == input.Projection.Revision {
			garrison = next.Move.Garrison
		}
		if previous == nil {
			ids := make([]string, len(next.OriginalSlots))
			for i, slot := range next.OriginalSlots {
				ids[i] = slot.ID
			}
			flags := make(map[string]bool, len(ids))
			for _, slot := range next.OriginalSlots {
				flags[slot.ID] = !slot.Disabled
			}
			born, err := BeginOwnedRallyPassWithExecution(ctx, input, next.TaskID, ids, next.TargetTileID, next.Needed, flags)
			if err != nil {
				return nil, err
			}
			if !sameRallyPass(born, next) {
				step, err := NextOwnedRallyPassCommand(ctx, input, *born, garrison)
				if err != nil {
					return nil, err
				}
				if !sameRallyPass(step.Next, next) {
					return nil, fmt.Errorf("new rally pass is not current native source birth/body")
				}
			}
		} else if !sameRallyPass(previous, next) {
			if previous.Generation != next.Generation || previous.Schema != next.Schema || previous.Identity != next.Identity || previous.TaskID != next.TaskID || previous.CreatedRevision != next.CreatedRevision || previous.CreatedTurn != next.CreatedTurn || previous.TargetTileID != next.TargetTileID || previous.Needed != next.Needed || previous.ExecutionVersion != next.ExecutionVersion || !reflect.DeepEqual(previous.OriginalSlots, next.OriginalSlots) {
				return nil, fmt.Errorf("owned rally parent/source birth rebound")
			}
			step, err := NextOwnedRallyPassCommand(ctx, input, *previous, garrison)
			if err != nil {
				return nil, err
			}
			if !sameRallyPass(step.Next, next) {
				return nil, fmt.Errorf("owned rally aliases/actions/bodies lack actual source transition")
			}
		}
		work.Generation = next.Generation
	}
	work.Pass = next
	raw, err := json.Marshal(work)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxOwnedRallyPassWorkBytes {
		return nil, fmt.Errorf("owned rally pass exceeds work bound")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, ownedRallyPassWorkKey, raw, hex.EncodeToString(sum[:]))
}
