package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const ownedRallyGroupWorkVersion = "ctp2-observed-rally-group-work-v1"
const ownedRallyGroupWorkKey = "rally_group"
const MaxOwnedRallyGroupWorkBytes = 64 << 10

type ownedRallyGroupWork struct {
	Schema   string             `json:"schema"`
	Identity ControllerIdentity `json:"identity"`
	Group    *OwnedRallyGroup   `json:"group,omitempty"`
}

func ownedRallyGroupFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*OwnedRallyGroup, error) {
	raw, present := root[ownedRallyGroupWorkKey]
	if !present {
		return nil, nil
	}
	var work ownedRallyGroupWork
	if err := decodeCanonicalControllerEnvelope(ctx, raw, MaxOwnedRallyGroupWorkBytes, &work); err != nil {
		return nil, err
	}
	if work.Schema != ownedRallyGroupWorkVersion || work.Identity != input.Identity() {
		return nil, fmt.Errorf("foreign/unsupported rally group work")
	}
	if work.Group != nil {
		if err := validateOwnedRallyGroup(ctx, input, *work.Group); err != nil {
			return nil, err
		}
		if err := validateControllerComponentTurn(input, work.Group.CreatedTurn); err != nil {
			return nil, err
		}
	}
	return work.Group, nil
}
func OwnedRallyGroupFromWork(ctx context.Context, input ControllerInput) (*OwnedRallyGroup, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return ownedRallyGroupFromRoot(ctx, input, root)
}

// Immutable reverse grouping work is only a proposed ordinary-command CAS.
// Actual canonical membership (or a failed admitted reference) permits cleanup.
func PrepareOwnedRallyGroupCheckpoint(ctx context.Context, input ControllerInput, group *OwnedRallyGroup) (*engine.AIWorkTransition, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	previous, err := ownedRallyGroupFromRoot(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if group == nil {
		if previous == nil {
			return nil, nil
		}
		step, err := NextOwnedRallyGroupCommand(ctx, input, *previous)
		if err != nil {
			return nil, err
		}
		if !step.Known || step.Status != retail.TaskComplete && step.Status != retail.TaskFailed {
			return nil, fmt.Errorf("rally group cannot disappear before actual completion/failure")
		}
	} else {
		if err := validateOwnedRallyGroup(ctx, input, *group); err != nil {
			return nil, err
		}
		if previous == nil && (group.CreatedRevision != input.Projection.Revision || group.CreatedTurn != input.Projection.Turn) {
			return nil, fmt.Errorf("new rally group must begin at current snapshot")
		}
		if previous != nil {
			before, _ := json.Marshal(previous)
			next, _ := json.Marshal(group)
			if !bytes.Equal(before, next) {
				return nil, fmt.Errorf("rally group units/order/target cannot rebind")
			}
		}
	}
	raw, err := json.Marshal(ownedRallyGroupWork{Schema: ownedRallyGroupWorkVersion, Identity: input.Identity(), Group: group})
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxOwnedRallyGroupWorkBytes {
		return nil, fmt.Errorf("rally grouping work exceeds bound")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, ownedRallyGroupWorkKey, raw, hex.EncodeToString(sum[:]))
}
