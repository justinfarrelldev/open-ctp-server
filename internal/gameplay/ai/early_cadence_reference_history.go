package ai

import (
	"context"
	"fmt"
	"reflect"
)

// BeginEarlyCadenceReferenceRecovery reads only an exact still-outstanding
// archived request. Retired UNKNOWN and compacted generations cannot resurrect.
func BeginEarlyCadenceReferenceRecovery(ctx context.Context, input ControllerInput, reference EarlyCadenceReference) (*EarlyCadenceBodyRecovery, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil {
		return nil, err
	}
	if memory != nil && memory.Reconciliation != nil {
		for _, saved := range memory.Reconciliation.Outstanding {
			if reflect.DeepEqual(saved, reference) {
				return beginEarlyCadencePendingRecovery(ctx, input, saved.Pending)
			}
		}
	}
	return nil, fmt.Errorf("no exact outstanding early reference")
}
func beginEarlyCadencePendingRecovery(ctx context.Context, input ControllerInput, pending EarlyCadencePending) (*EarlyCadenceBodyRecovery, error) {
	pending, err := cloneEarlyCadence(pending)
	if err != nil {
		return nil, err
	}
	recovery := &EarlyCadenceBodyRecovery{identity: input.Identity(), pending: pending, revision: input.Projection.Revision, turn: input.Projection.Turn, through: input.EventSequence, cursor: OrdinaryBodyHistoryCursor{Sequence: pending.Sequence, ActorOrdinal: -1}, lastRevision: pending.Revision, lastTurn: pending.Turn}
	return recovery, validateEarlyCadenceBodyRecovery(ctx, input, *recovery)
}
func savedEarlyCadencePending(memory *StrategicCheckpoint, id string) *EarlyCadencePending {
	if memory == nil {
		return nil
	}
	if memory.Pending != nil && memory.Pending.CommandID == id {
		return memory.Pending
	}
	if memory.Reconciliation != nil {
		for _, reference := range memory.Reconciliation.Outstanding {
			if reference.Pending.CommandID == id {
				pending := reference.Pending
				return &pending
			}
		}
	}
	return nil
}
