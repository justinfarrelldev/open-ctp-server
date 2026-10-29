package ai

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func ownedCapacityRallyState(t *testing.T, targetCount, sourceCount int) engine.State {
	t.Helper()
	state := ownedCarrierTaskState(t)
	var prototype, enemy engine.Unit
	for _, u := range state.Units {
		if u.ID == "flex" {
			prototype = u
		}
		if u.ID == "enemy" {
			enemy = u
		}
	}
	state.Units = []engine.Unit{enemy}
	state.Armies = nil
	for _, army := range []struct {
		id    string
		count int
	}{{"a", targetCount}, {"b", sourceCount}} {
		row := engine.Army{ID: army.id, OwnerID: "own"}
		for i := 0; i < army.count; i++ {
			u := prototype
			u.ID = fmt.Sprintf("%s-%02d", army.id, i)
			u.ArmyID = army.id
			state.Units = append(state.Units, u)
			row.UnitIDs = append(row.UnitIDs, u.ID)
		}
		state.Armies = append(state.Armies, row)
	}
	return state
}

// Group_With reverse order; AI-046 clips BEFORE any leave, preserving every
// original unit in exactly one actual army. Original max stack remains12.
func TestOwnedRallyCapacityPrefixActualCommandsAndProtectedRemainder(t *testing.T) {
	ctx := context.Background()
	state := ownedCapacityRallyState(t, 11, 3)
	in := ownedRallyPassInput(t, state)
	begin, err := BeginOwnedRallyGroup(ctx, in, "capacity-group", "army:a", "army:b")
	if err != nil || begin.Group == nil || !begin.Known {
		t.Fatalf("capacity-safe native prefix unavailable %+v/%v", begin, err)
	}
	group := begin.Group
	if len(group.Transfers) != 1 || group.Transfers[0] != "b-02" || len(group.SourceRemainder) != 2 || group.SourceRemainder[0] != "b-00" || group.SourceRemainder[1] != "b-01" {
		t.Fatal("source reverse fitting prefix/remainder changed")
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("capacity"), RNG: noSettlementCheckpointRNG{}}
	for i := 0; i < 2; i++ {
		in = ownedRallyPassInput(t, state)
		if i > 0 {
			group, err = OwnedRallyGroupFromWork(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
		}
		step, err := NextOwnedRallyGroupCommand(ctx, in, *group)
		if err != nil || step.Command == nil || step.Command.EntityID != "b-02" {
			t.Fatal("body detached unreserved remainder", err)
		}
		work, err := PrepareOwnedRallyGroupCheckpoint(ctx, in, group)
		if err != nil {
			t.Fatal(err)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("capacity-%d", i), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
		bad := command
		bad.Payload = []byte(`{}`)
		if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
			t.Fatal("bad body committed source refs")
		}
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale source prefix applied twice")
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	in = ownedRallyPassInput(t, state)
	group, err = OwnedRallyGroupFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyGroupCommand(ctx, in, *group)
	if err != nil || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("actual target/remainder membership not complete", err)
	}
	counts := map[string]int{}
	for _, u := range state.Units {
		if u.OwnerID == "own" {
			counts[u.ArmyID]++
		}
	}
	if counts["a"] != 12 || counts["b"] != 2 || counts[""] != 0 {
		t.Fatalf("AI-046 unit orphan/loss at capacity %+v", counts)
	}
	// Even AFTER selected transfers joined, the protected remainder must still
	// occupy its immutable source army; disappearance is not a successful merge.
	for i := range in.Projection.Units {
		if in.Projection.Units[i].ID == "b-00" {
			in.Projection.Units[i].ArmyID = ""
		}
	}
	step, err = NextOwnedRallyGroupCommand(ctx, in, *group)
	if err != nil || step.Status != retail.TaskFailed {
		t.Fatal("missing protected source remainder fabricated completion", err)
	}
}
func TestOwnedRallyCapacityAll144NativeCountPairsPreserveExactReversePrefix(t *testing.T) {
	ctx := context.Background()
	for a := 1; a <= 12; a++ {
		for b := 1; b <= 12; b++ {
			in := ownedRallyPassInput(t, ownedCapacityRallyState(t, a, b))
			begin, err := BeginOwnedRallyGroup(ctx, in, "count-pair", "army:a", "army:b")
			if err != nil || begin.Group == nil {
				t.Fatalf("source count pair %d/%d %+v/%v", a, b, begin, err)
			}
			want := min(12-a, b)
			if len(begin.Group.Transfers) != want || len(begin.Group.SourceRemainder) != b-want {
				t.Fatal("capacity prefix length not native bound")
			}
			for i, id := range begin.Group.Transfers {
				if id != fmt.Sprintf("b-%02d", b-1-i) {
					t.Fatal("capacity qualification reordered source reverse history")
				}
			}
			for i, id := range begin.Group.SourceRemainder {
				if id != fmt.Sprintf("b-%02d", i) {
					t.Fatal("excess source order/reference lost")
				}
			}
		}
	}
}
func TestOwnedRallyFullTargetDoesNotDetachAnySourceUnit(t *testing.T) {
	ctx := context.Background()
	state := ownedCapacityRallyState(t, 12, 2)
	in := ownedRallyPassInput(t, state)
	begin, err := BeginOwnedRallyGroup(ctx, in, "full-target", "army:a", "army:b")
	if err != nil || begin.Group == nil {
		t.Fatal("full target source attempt lost", err)
	}
	if len(begin.Group.Transfers) != 0 || len(begin.Group.SourceRemainder) != 2 {
		t.Fatal("full target reserved source detachment")
	}
	step, err := NextOwnedRallyGroupCommand(ctx, in, *begin.Group)
	if err != nil || !step.Known || step.Command != nil || step.Status != retail.TaskComplete {
		t.Fatal("full target emitted a corrupting/noop command", err)
	}
}
