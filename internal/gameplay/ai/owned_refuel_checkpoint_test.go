package ai

import (
	"context"
	"reflect"
	"testing"
)

func TestOwnedRefuelCheckpointPreservesMissionAndRequiresRealTerminalFacts(t *testing.T) {
	input := ownedRefuelFixture()
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || begin.Mission == nil {
		t.Fatal(err)
	}
	saved, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, begin.Mission)
	if err != nil || saved.ExpectedSequence != 0 || saved.Next.Sequence != 1 {
		t.Fatal("refuel work did not use ordinary CAS")
	}
	input.Work = &saved.Next
	restored, err := OwnedRefuelFromWork(context.Background(), input)
	if err != nil || !reflect.DeepEqual(restored, begin.Mission) {
		t.Fatal("immutable source refuel mission changed on restart")
	}
	if _, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, nil); err == nil {
		t.Fatal("refuel mission cleared before actual position/cargo completion or target failure")
	}
	changed := *restored
	changed.TargetID = "other-airport"
	if _, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, &changed); err == nil {
		t.Fatal("refuel mission silently changed its selected destination")
	}
	input.Projection.Units[0].TileID = "t3"
	input.Projection.Revision++
	cleared, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, nil)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &cleared.Next
	if restored, err := OwnedRefuelFromWork(context.Background(), input); err != nil || restored != nil {
		t.Fatal("completed actual refuel mission refs not cleared")
	}
	if _, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, begin.Mission); err == nil {
		t.Fatal("completed mission resurrected from an older creation snapshot")
	}
}
