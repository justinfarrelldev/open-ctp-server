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

const ownedTransportWorkVersion = "ctp2-observed-transport-work-v1"
const ownedTransportWorkKey = "transport_reservation"
const MaxOwnedTransportWorkBytes = 64 << 10

type ownedTransportWork struct {
	Schema   string                     `json:"schema"`
	Identity ControllerIdentity         `json:"identity"`
	Plan     *OwnedTransportReservation `json:"plan,omitempty"`
}

func ownedTransportFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*OwnedTransportReservation, error) {
	raw, present := root[ownedTransportWorkKey]
	if !present {
		return nil, nil
	}
	var envelope controllerComponentEnvelope
	if err := decodeStrictControllerJSON(raw, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Data) == 0 || len(envelope.Data) > MaxOwnedTransportWorkBytes || !controllerHashValid(envelope.SHA256) {
		return nil, fmt.Errorf("invalid transport work bytes/digest")
	}
	sum := sha256.Sum256(envelope.Data)
	if hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return nil, fmt.Errorf("transport work digest mismatch")
	}
	var work ownedTransportWork
	if err := decodeStrictControllerJSON(envelope.Data, &work); err != nil {
		return nil, err
	}
	if work.Schema != ownedTransportWorkVersion || work.Identity != input.Identity() {
		return nil, fmt.Errorf("foreign/unsupported transport work")
	}
	canonical, err := json.Marshal(work)
	if err != nil || !bytes.Equal(canonical, envelope.Data) {
		return nil, fmt.Errorf("noncanonical transport work")
	}
	if work.Plan != nil {
		if err := validateOwnedTransportReservation(ctx, input, *work.Plan); err != nil {
			return nil, err
		}
		if err := validateControllerComponentTurn(input, work.Plan.CreatedTurn); err != nil {
			return nil, err
		}
	}
	return work.Plan, nil
}

// OwnedTransportFromWork restores only this actor's reservation, not a second
// authority/cursor. Actual canonical cargo membership determines progress.
func OwnedTransportFromWork(ctx context.Context, input ControllerInput) (*OwnedTransportReservation, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return ownedTransportFromRoot(ctx, input, root)
}

// PrepareOwnedTransportCheckpoint binds the immutable reservation (or terminal
// tombstone) to the NEXT ordinary command's expected work CAS. Nothing persists
// here. In-progress refs cannot disappear or change carrier/order on restart.
func PrepareOwnedTransportCheckpoint(ctx context.Context, input ControllerInput, plan *OwnedTransportReservation) (*engine.AIWorkTransition, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	previous, err := ownedTransportFromRoot(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		if previous == nil {
			return nil, nil
		}
		step, err := NextOwnedTransportCommand(ctx, input, *previous)
		if err != nil {
			return nil, err
		}
		if !step.Known || step.Status != retail.TaskComplete && step.Status != retail.TaskFailed {
			return nil, fmt.Errorf("active transport reservation cannot be discarded before actual completion/failure")
		}
	} else {
		if err := validateOwnedTransportReservation(ctx, input, *plan); err != nil {
			return nil, err
		}
		if previous != nil {
			before, _ := json.Marshal(previous)
			next, _ := json.Marshal(plan)
			if !bytes.Equal(before, next) {
				return nil, fmt.Errorf("owned transport reservation refs/order cannot rebind")
			}
		}
	}
	raw, err := json.Marshal(ownedTransportWork{Schema: ownedTransportWorkVersion, Identity: input.Identity(), Plan: plan})
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxOwnedTransportWorkBytes {
		return nil, fmt.Errorf("owned transport work exceeds bound")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, ownedTransportWorkKey, raw, hex.EncodeToString(sum[:]))
}
