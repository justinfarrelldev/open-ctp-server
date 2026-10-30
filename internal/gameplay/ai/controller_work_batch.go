package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// ControllerWorkBatch stages source-pure component transitions before the next
// REAL ordinary action/pass. It is a planning workspace, never an independent
// persistence/resource authority. Regardless of pure transition count, only one
// original expected sequence/hash CAS is emitted for that accepted command.
type ControllerWorkBatch struct {
	original, staged ControllerInput
	changed          bool
}

func cloneControllerWorkInput(input ControllerInput) ControllerInput {
	if input.Work != nil {
		copy := *input.Work
		copy.Data = append([]byte(nil), copy.Data...)
		input.Work = &copy
	}
	return input
}
func NewControllerWorkBatch(ctx context.Context, input ControllerInput) (*ControllerWorkBatch, error) {
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	// Validate ORIGINAL task work before any draft can advance its saved turn;
	// otherwise a postdated old component could be laundered by an unrelated
	// source-pure phase update. Validate the final task graph again at Checkpoint.
	if err := validateControllerTaskResources(ctx, input, root); err != nil {
		return nil, err
	}
	if input.Work != nil && input.Work.Sequence == math.MaxUint64 {
		return nil, fmt.Errorf("controller work sequence exhausted")
	}
	return &ControllerWorkBatch{original: cloneControllerWorkInput(input), staged: cloneControllerWorkInput(input)}, nil
}

// Input returns owned draft work with the SAME read-only observer snapshot.
// Staged counters/hashes are only local preconditions for component preparers;
// they are never submitted. Checkpoint restores the original authoritative CAS.
func (b *ControllerWorkBatch) Input() ControllerInput {
	if b == nil {
		return ControllerInput{}
	}
	return cloneControllerWorkInput(b.staged)
}
func (b *ControllerWorkBatch) Append(ctx context.Context, transition *engine.AIWorkTransition) error {
	if b == nil || ctx == nil {
		return fmt.Errorf("controller work batch requires workspace/context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if transition == nil {
		return nil
	}
	expected := uint64(0)
	hash := ""
	if b.staged.Work != nil {
		expected = b.staged.Work.Sequence
		hash = b.staged.Work.ContentHash
	}
	if expected == math.MaxUint64 || transition.ExpectedSequence != expected || transition.ExpectedHash != hash || transition.Next.Sequence != expected+1 || transition.Next.PlayerID != b.staged.Projection.ViewerPlayerID || transition.Next.Turn != b.staged.Projection.Turn {
		return fmt.Errorf("foreign/stale/unbound controller draft transition")
	}
	checked, err := engine.NewAIPlayerWork(transition.Next.PlayerID, transition.Next.Turn, transition.Next.Sequence, transition.Next.Data)
	if err != nil || checked.ContentHash != transition.Next.ContentHash {
		return fmt.Errorf("invalid controller draft bytes/digest")
	}
	candidate := b.staged
	candidate.Work = &checked
	nextRoot, err := controllerWorkRoot(ctx, candidate)
	if err != nil {
		return err
	}
	previousRoot, err := controllerWorkRoot(ctx, b.staged)
	if err != nil {
		return err
	}
	for key := range previousRoot {
		if _, present := nextRoot[key]; !present {
			return fmt.Errorf("controller draft silently removed component/root field %q", key)
		}
	}
	if err := validateControllerTaskDraft(ctx, b.staged, previousRoot, candidate, nextRoot); err != nil {
		return err
	}
	// Pure updates must not consume a finite work counter. Keeping the original
	// sequence in the draft also permits arbitrarily many pure components when
	// exactly ONE uint64 sequence remains for the next accepted ordinary command.
	sequence := uint64(1)
	if b.original.Work != nil {
		sequence = b.original.Work.Sequence
	}
	owned, err := engine.NewAIPlayerWork(checked.PlayerID, checked.Turn, sequence, checked.Data)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b.staged.Work = &owned
	b.changed = true
	return nil
}

// Reuse the SAME domain preparer contracts for raw draft transitions too:
// opaque fresh work CAS is not evidence of task birth, immutable refs or safe
// terminal clear. Only changed task components need this additional check.
func validateControllerTaskDraft(ctx context.Context, previous ControllerInput, before map[string]json.RawMessage, next ControllerInput, after map[string]json.RawMessage) error {
	if err := validateDiplomaticControllerDraft(ctx, previous, before, next, after); err != nil {
		return err
	}
	if !bytes.Equal(before[schedulerRuntimeWorkKey], after[schedulerRuntimeWorkKey]) {
		if err := ValidateSettlementSchedulerDraft(ctx, previous, next); err != nil {
			return err
		}
	}
	if !bytes.Equal(before[strategicCheckpointWorkKey], after[strategicCheckpointWorkKey]) {
		if err := ValidateEarlyCadenceDraft(ctx, previous, next); err != nil {
			return err
		}
	}
	if !bytes.Equal(before[settlementHistoryWorkKey], after[settlementHistoryWorkKey]) {
		oldMemory, err := settlementHistoryFromRoot(ctx, previous, before)
		if err != nil {
			return err
		}
		memory, err := settlementHistoryFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		if oldMemory != nil && oldMemory.CityOrderVersion != "" || memory != nil && memory.CityOrderVersion != "" {
			if memory == nil {
				return fmt.Errorf("native city-order work cannot be discarded")
			}
			expected, err := PrepareSettlementHistoryCheckpoint(ctx, previous, *memory)
			if err != nil {
				return err
			}
			var expectedRoot map[string]json.RawMessage
			if err := json.Unmarshal(expected.Next.Data, &expectedRoot); err != nil {
				return err
			}
			if !bytes.Equal(expectedRoot[settlementHistoryWorkKey], after[settlementHistoryWorkKey]) {
				return fmt.Errorf("native city-list raw draft changed owner chronology/header")
			}
		}
	}
	if !bytes.Equal(before[governorBuildWorkKey], after[governorBuildWorkKey]) {
		ledger, err := governorBuildLedgerFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		expected, err := PrepareGovernorBuildLedgerCheckpoint(ctx, previous, ledger)
		if err != nil {
			return err
		}
		if expected == nil {
			return fmt.Errorf("accepted-build raw draft has no source transition")
		}
		var expectedRoot map[string]json.RawMessage
		if err := json.Unmarshal(expected.Next.Data, &expectedRoot); err != nil {
			return err
		}
		if !bytes.Equal(expectedRoot[governorBuildWorkKey], after[governorBuildWorkKey]) {
			return fmt.Errorf("accepted-build raw draft forged component generation/header")
		}
	}
	if !bytes.Equal(before[ownedRallyPassWorkKey], after[ownedRallyPassWorkKey]) {
		pass, err := ownedRallyPassFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		expected, err := PrepareOwnedRallyPassCheckpoint(ctx, previous, pass)
		if err != nil {
			return err
		}
		if expected == nil {
			return fmt.Errorf("rally pass raw draft has no source transition")
		}
		var expectedRoot map[string]json.RawMessage
		if err := json.Unmarshal(expected.Next.Data, &expectedRoot); err != nil {
			return err
		}
		if !bytes.Equal(expectedRoot[ownedRallyPassWorkKey], after[ownedRallyPassWorkKey]) {
			return fmt.Errorf("rally pass raw draft forged source generation/component header")
		}
	}
	if !bytes.Equal(before[ownedTransportWorkKey], after[ownedTransportWorkKey]) {
		plan, err := ownedTransportFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		if _, err := PrepareOwnedTransportCheckpoint(ctx, previous, plan); err != nil {
			return err
		}
	}
	if !bytes.Equal(before[ownedRefuelWorkKey], after[ownedRefuelWorkKey]) {
		mission, err := ownedRefuelFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		if _, err := PrepareOwnedRefuelCheckpoint(ctx, previous, mission); err != nil {
			return err
		}
	}
	if !bytes.Equal(before[ownedRallyGroupWorkKey], after[ownedRallyGroupWorkKey]) {
		group, err := ownedRallyGroupFromRoot(ctx, next, after)
		if err != nil {
			return err
		}
		if _, err := PrepareOwnedRallyGroupCheckpoint(ctx, previous, group); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func validateControllerTaskResources(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) error {
	if err := validateDiplomaticControllerRoot(ctx, input, root); err != nil {
		return err
	}
	if _, err := strategicCheckpointFromRoot(ctx, input, root); err != nil {
		return err
	}
	if _, err := governorBuildLedgerFromRoot(ctx, input, root); err != nil {
		return err
	}
	transport, err := ownedTransportFromRoot(ctx, input, root)
	if err != nil {
		return err
	}
	refuel, err := ownedRefuelFromRoot(ctx, input, root)
	if err != nil {
		return err
	}
	group, err := ownedRallyGroupFromRoot(ctx, input, root)
	if err != nil {
		return err
	}
	pass, err := ownedRallyPassFromRoot(ctx, input, root)
	if err != nil {
		return err
	}
	scheduler, err := schedulerRuntimeFromRoot(ctx, input, nil, root)
	if err != nil {
		return err
	}
	if scheduler != nil {
		if _, present := root[goalMemoryWorkKey]; present {
			return fmt.Errorf("scheduler cannot duplicate independently owned goal roster")
		}
	}
	reserved := make(map[string]string)
	claim := func(owner, key string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if previous, present := reserved[key]; present && previous != owner {
			return fmt.Errorf("overlapping source task reservation for owned resource %q", key)
		}
		reserved[key] = owner
		return nil
	}
	resources := make(map[string][]string)
	if scheduler != nil {
		keys, err := SettlementSchedulerResourceKeys(ctx, input, *scheduler)
		if err != nil {
			return err
		}
		resources[schedulerRuntimeWorkKey] = keys
	}
	if transport != nil {
		keys := []string{"agent:" + transport.RequestAgentID, "agent:" + transport.TargetAgentID}
		for _, assignment := range transport.Assignments {
			keys = append(keys, "unit:"+assignment.UnitID, "unit:"+assignment.TransportID)
		}
		resources[ownedTransportWorkKey] = keys
	}
	if refuel != nil {
		keys := []string{"agent:" + refuel.AgentID}
		for _, id := range refuel.UnitIDs {
			keys = append(keys, "unit:"+id)
		}
		if refuel.Transport != nil {
			keys = append(keys, "agent:"+refuel.Transport.TargetAgentID)
			for _, assignment := range refuel.Transport.Assignments {
				keys = append(keys, "unit:"+assignment.TransportID)
			}
		}
		resources[ownedRefuelWorkKey] = keys
	}
	if group != nil {
		keys := []string{"agent:" + group.TargetAgentID, "agent:" + group.SourceAgentID, "agent:army:" + group.TargetArmyID}
		for _, members := range [][]string{group.TargetUnits, group.Transfers, group.SourceRemainder} {
			for _, id := range members {
				keys = append(keys, "unit:"+id)
			}
		}
		resources[ownedRallyGroupWorkKey] = keys
	}
	if pass != nil {
		var keys []string
		for _, slot := range pass.OriginalSlots {
			keys = append(keys, "agent:"+slot.AgentID)
			for _, id := range slot.UnitIDs {
				keys = append(keys, "unit:"+id)
			}
		}
		for _, slot := range pass.Slots {
			if !slot.Absorbed {
				keys = append(keys, "agent:"+slot.AgentID)
			}
		}
		if pass.Group != nil {
			keys = append(keys, "agent:army:"+pass.Group.TargetArmyID)
		}
		resources[ownedRallyPassWorkKey] = keys
	}
	// Fixed type order keeps deterministic first conflict diagnostics too.
	for _, kind := range []string{ownedTransportWorkKey, ownedRefuelWorkKey, ownedRallyGroupWorkKey, ownedRallyPassWorkKey, schedulerRuntimeWorkKey} {
		for _, key := range resources[kind] {
			if err := claim(kind, key); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

// Checkpoint emits no bookkeeping command and commits nothing. Empty workspaces
// produce no transition. Actual task overlap is rejected before authority sees
// any command; terminal clears and new source work can share the same real CAS.
func (b *ControllerWorkBatch) Checkpoint(ctx context.Context) (*engine.AIWorkTransition, error) {
	if b == nil || ctx == nil {
		return nil, fmt.Errorf("controller work batch requires workspace/context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !b.changed {
		return nil, nil
	}
	root, err := controllerWorkRoot(ctx, b.staged)
	if err != nil {
		return nil, err
	}
	if err := validateControllerTaskResources(ctx, b.staged, root); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return prepareControllerRootWork(b.original, root)
}
