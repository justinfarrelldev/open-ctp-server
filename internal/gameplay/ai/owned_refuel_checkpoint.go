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

const ownedRefuelWorkVersion = "ctp2-observed-refuel-work-v1"
const ownedRefuelWorkKey = "refuel_mission"
const MaxOwnedRefuelWorkBytes = 64 << 10

type ownedRefuelWork struct {
	Schema   string              `json:"schema"`
	Identity ControllerIdentity  `json:"identity"`
	Mission  *OwnedRefuelMission `json:"mission,omitempty"`
}

func ownedRefuelFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*OwnedRefuelMission, error) {
	raw, present := root[ownedRefuelWorkKey]
	if !present {
		return nil, nil
	}
	var work ownedRefuelWork
	if err := decodeCanonicalControllerEnvelope(ctx, raw, MaxOwnedRefuelWorkBytes, &work); err != nil {
		return nil, err
	}
	if work.Schema != ownedRefuelWorkVersion || work.Identity != input.Identity() {
		return nil, fmt.Errorf("foreign/unsupported refuel work")
	}
	if work.Mission != nil {
		if err := validateOwnedRefuelMission(ctx, input, *work.Mission); err != nil {
			return nil, err
		}
		if err := validateControllerComponentTurn(input, work.Mission.CreatedTurn); err != nil {
			return nil, err
		}
	}
	return work.Mission, nil
}
func OwnedRefuelFromWork(ctx context.Context, input ControllerInput) (*OwnedRefuelMission, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return ownedRefuelFromRoot(ctx, input, root)
}

// Preparing work is not committing work. Immutable mission + nested carrier
// reservations persist only with the next accepted ordinary source action/pass.
func PrepareOwnedRefuelCheckpoint(ctx context.Context, input ControllerInput, mission *OwnedRefuelMission) (*engine.AIWorkTransition, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	previous, err := ownedRefuelFromRoot(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if mission == nil {
		if previous == nil {
			return nil, nil
		}
		step, err := NextOwnedRefuelCommand(ctx, input, *previous)
		if err != nil {
			return nil, err
		}
		if !step.Known || step.Status != retail.TaskComplete && step.Status != retail.TaskFailed {
			return nil, fmt.Errorf("active refuel mission cannot disappear before actual completion/failure")
		}
	} else {
		if err := validateOwnedRefuelMission(ctx, input, *mission); err != nil {
			return nil, err
		}
		if previous == nil && (mission.CreatedRevision != input.Projection.Revision || mission.CreatedTurn != input.Projection.Turn) {
			return nil, fmt.Errorf("new refuel mission must begin at current snapshot")
		}
		if previous != nil {
			before, _ := json.Marshal(previous)
			next, _ := json.Marshal(mission)
			if !bytes.Equal(before, next) {
				return nil, fmt.Errorf("refuel mission target/membership/reservations cannot rebind")
			}
		}
	}
	raw, err := json.Marshal(ownedRefuelWork{Schema: ownedRefuelWorkVersion, Identity: input.Identity(), Mission: mission})
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxOwnedRefuelWorkBytes {
		return nil, fmt.Errorf("refuel mission work exceeds bound")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, ownedRefuelWorkKey, raw, hex.EncodeToString(sum[:]))
}
