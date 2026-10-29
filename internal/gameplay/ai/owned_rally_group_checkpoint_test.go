package ai

import (
	"context"
	"reflect"
	"testing"
)

func TestOwnedRallyGroupCannotReserveActiveTransportActorsAgain(t *testing.T) {
	input := ownedTransportFixture()
	transport, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	group, err := BeginOwnedRallyGroup(context.Background(), input, "rally-1", "army:deck", "army:flight")
	if err != nil || group.Group == nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	first, err := PrepareOwnedTransportCheckpoint(context.Background(), batch.Input(), transport.Reservation)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	second, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), batch.Input(), group.Group)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if _, err := batch.Checkpoint(context.Background()); err == nil {
		t.Fatal("rally grouping and transport simultaneously reserved identical physical agents/units")
	}
}
func TestOwnedRallyGroupCheckpointOwnsReverseOrderAndClearsOnlyActualMembership(t *testing.T) {
	input := ownedRallyGroupFixture()
	begin, err := BeginOwnedRallyGroup(context.Background(), input, "rally-group-1", "army:target", "army:source")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), input, begin.Group)
	if err != nil || saved.Next.Sequence != 1 || saved.ExpectedSequence != 0 {
		t.Fatal("rally grouping missed ordinary work CAS")
	}
	input.Work = &saved.Next
	group, err := OwnedRallyGroupFromWork(context.Background(), input)
	if err != nil || !reflect.DeepEqual(group, begin.Group) {
		t.Fatal("restart lost immutable native reverse grouping plan")
	}
	if _, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), input, nil); err == nil {
		t.Fatal("pending grouping refs discarded before actual transfer")
	}
	changed := *group
	changed.Transfers = append([]string(nil), group.Transfers...)
	changed.Transfers[0], changed.Transfers[1] = changed.Transfers[1], changed.Transfers[0]
	if _, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), input, &changed); err == nil {
		t.Fatal("persisted reverse source ordering rebound")
	}
	input.Projection.Units[1].ArmyID = "target"
	input.Projection.Units[2].ArmyID = "target"
	input.Projection.Revision++
	cleared, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), input, nil)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &cleared.Next
	if group, err := OwnedRallyGroupFromWork(context.Background(), input); err != nil || group != nil {
		t.Fatal("terminal actual grouping refs survived cleanup")
	}
	if _, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), input, begin.Group); err == nil {
		t.Fatal("old grouping task resurrected after terminal cleanup")
	}
}
