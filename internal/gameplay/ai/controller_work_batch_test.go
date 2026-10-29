package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestControllerWorkBatchCollapsesPureComponentTransitionsIntoOneOrdinaryCAS(t *testing.T) {
	input := ownedRefuelFixture()
	base, err := engine.NewAIPlayerWork("own", 12, 8, []byte(`{"large":9007199254740993,"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &base
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	original := append([]byte(nil), base.Data...)
	for _, key := range []string{"phase", "demand_cache", "native_clock"} {
		staged := batch.Input()
		root, err := controllerWorkRoot(context.Background(), staged)
		if err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{"value":1}`)
		sum := sha256.Sum256(raw)
		transition, err := prepareControllerComponentWork(staged, root, key, raw, hex.EncodeToString(sum[:]))
		if err != nil {
			t.Fatal(err)
		}
		if err := batch.Append(context.Background(), transition); err != nil {
			t.Fatal(err)
		}
		transition.Next.Data[0] = 'x'
	}
	result, err := batch.Checkpoint(context.Background())
	if err != nil || result.ExpectedSequence != 8 || result.ExpectedHash != base.ContentHash || result.Next.Sequence != 9 || !bytes.Contains(result.Next.Data, []byte(`9007199254740993`)) {
		t.Fatal("pure component planning consumed multiple work sequences, changed source root values or aliased caller transition")
	}
	root, err := controllerWorkRoot(context.Background(), ControllerInput{GameID: input.GameID, Version: input.Version, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, Projection: input.Projection, Work: &result.Next})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"phase", "demand_cache", "native_clock"} {
		if _, present := root[key]; !present {
			t.Fatal("batched source component disappeared")
		}
	}
	if !bytes.Equal(original, input.Work.Data) {
		t.Fatal("batch mutated authoritative input work")
	}
}
func TestControllerWorkBatchRetiresAndStartsRefuelMissionInOneOrdinaryCAS(t *testing.T) {
	input := ownedRefuelFixture()
	old, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, old.Mission)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &saved.Next
	nextUnit := input.Projection.Units[0]
	nextUnit.ID = "next"
	input.Projection.Units[0].TileID = "t3"
	input.Projection.Units = append(input.Projection.Units, nextUnit)
	input.Projection.Revision++
	next, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-2", "unit:next")
	if err != nil || next.Mission == nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	clear, err := PrepareOwnedRefuelCheckpoint(context.Background(), batch.Input(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), clear); err != nil {
		t.Fatal(err)
	}
	create, err := PrepareOwnedRefuelCheckpoint(context.Background(), batch.Input(), next.Mission)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), create); err != nil {
		t.Fatal(err)
	}
	result, err := batch.Checkpoint(context.Background())
	if err != nil || result.ExpectedSequence != 1 || result.ExpectedHash != saved.Next.ContentHash || result.Next.Sequence != 2 {
		t.Fatal("terminal clear and next source mission consumed independent work CAS or rebound original precondition")
	}
	input.Work = &result.Next
	restored, err := OwnedRefuelFromWork(context.Background(), input)
	if err != nil || restored == nil || restored.TaskID != "refuel-2" {
		t.Fatal("source phase batch lost new mission after validated terminal clear")
	}
}
func TestControllerWorkBatchRejectsStaleForeignAndRootLossWithoutMutatingDraft(t *testing.T) {
	input := ownedRefuelFixture()
	base, err := engine.NewAIPlayerWork("own", 12, 8, []byte(`{"large":9007199254740993,"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &base
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	borrowed := batch.Input()
	borrowed.Work.Data[0] = 'x'
	if batch.Input().Work.Data[0] == 'x' {
		t.Fatal("caller mutated draft input work")
	}
	next, err := engine.NewAIPlayerWork("own", 12, 9, []byte(`{"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	transition := &engine.AIWorkTransition{ExpectedSequence: 8, ExpectedHash: base.ContentHash, Next: next}
	if err := batch.Append(context.Background(), transition); err == nil {
		t.Fatal("source pure batch silently discarded unrelated root field")
	}
	transition.ExpectedHash = "foreign"
	if err := batch.Append(context.Background(), transition); err == nil {
		t.Fatal("source batch accepted stale/foreign expected work hash")
	}
	if result, err := batch.Checkpoint(context.Background()); err != nil || result != nil {
		t.Fatal("rejected draft transition committed local changes")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := batch.Checkpoint(cancelled); err == nil || result != nil {
		t.Fatal("canceled source batch returned a checkpoint")
	}
}
func TestControllerWorkBatchCannotBypassTaskCreationFrontierWithRawPreparedTransition(t *testing.T) {
	old := ownedRefuelFixture()
	begin, err := BeginOwnedRefuelMission(context.Background(), old, "refuel-1", "unit:a")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareOwnedRefuelCheckpoint(context.Background(), old, begin.Mission)
	if err != nil {
		t.Fatal(err)
	}
	current := old
	current.Projection.Revision++
	batch, err := NewControllerWorkBatch(context.Background(), current)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), prepared); err == nil {
		t.Fatal("batch accepted an older task birth just because the opaque work CAS was fresh")
	}
}
func TestControllerWorkBatchDoesNotLaunderPostdatedSavedTaskOnPurePhaseChange(t *testing.T) {
	input := ownedRefuelFixture()
	input.Projection.Turn = 13
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, begin.Mission)
	if err != nil {
		t.Fatal(err)
	}
	oldTurn, err := engine.NewAIPlayerWork("own", 12, 1, prepared.Next.Data)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &oldTurn
	if _, err := NewControllerWorkBatch(context.Background(), input); err == nil {
		t.Fatal("batch accepted postdated original task and could launder it by advancing draft work turn")
	}
}
func TestControllerWorkBatchRejectsOverlappingActualTaskReservations(t *testing.T) {
	input := ownedTransportFixture()
	reservation, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	mission, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "army:flight")
	if err != nil || mission.Mission == nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	first, err := PrepareOwnedTransportCheckpoint(context.Background(), batch.Input(), reservation.Reservation)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	second, err := PrepareOwnedRefuelCheckpoint(context.Background(), batch.Input(), mission.Mission)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if _, err := batch.Checkpoint(context.Background()); err == nil {
		t.Fatal("source task graph reserved the same physical passengers/carrier twice")
	}
}
func TestControllerWorkBatchHandlesFinalSequenceAndNoOpWithoutConsumingTwice(t *testing.T) {
	input := ownedRefuelFixture()
	base, err := engine.NewAIPlayerWork("own", 12, math.MaxUint64-1, []byte(`{"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &base
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if transition, err := batch.Checkpoint(context.Background()); err != nil || transition != nil {
		t.Fatal("empty batch invented source progress")
	}
	for _, key := range []string{"one", "two"} {
		staged := batch.Input()
		root, err := controllerWorkRoot(context.Background(), staged)
		if err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{}`)
		sum := sha256.Sum256(raw)
		transition, err := prepareControllerComponentWork(staged, root, key, raw, hex.EncodeToString(sum[:]))
		if err != nil {
			t.Fatal(err)
		}
		if err := batch.Append(context.Background(), transition); err != nil {
			t.Fatal(err)
		}
	}
	result, err := batch.Checkpoint(context.Background())
	if err != nil || result.Next.Sequence != math.MaxUint64 {
		t.Fatal("pure batching overflowed before the one remaining actual ordinary work CAS")
	}
}
