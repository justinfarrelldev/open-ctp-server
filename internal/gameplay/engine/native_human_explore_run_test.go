package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"os"
	"reflect"
	"testing"
)

func TestHumanExploreRunReadsOneAdmittedPrivateFrame(t *testing.T) {
	path := os.Getenv("CTP_HUMAN_EXPLORE_FRAME")
	if path == "" {
		t.Skip("set CTP_HUMAN_EXPLORE_FRAME to a captured BeginScheduler trial")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var s State
	if e = json.Unmarshal(b, &s); e != nil {
		t.Fatal(e)
	}
	actor := s.NativeSourceTurn.Actor
	r, e := runtimeRulesForState(s)
	if e != nil {
		t.Fatal(e)
	}
	trial := nativeSourceResolutionSession{ctx: context.Background(), state: &s, runtime: r, actor: actor, processing: true}
	ref, e := CurrentNativeSourceCallbackReference(s, actor, NativeSourceCallbackBeginScheduler)
	if e != nil {
		t.Fatal(e)
	}
	player, _ := playerByIDValue(s, actor)
	slot := s.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	program, e := r.NativeController.Program()
	if e != nil {
		t.Fatal(e)
	}
	policies, e := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, goalpolicy.OrderPin{ContentHash: s.Rules.ContentHash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if e != nil {
		t.Fatal(e)
	}
	var goals []NativeSourceGoal
	for _, g := range append(append([]NativeSourceGoal{}, slot.Goals...), slot.NewGoals...) {
		if g.TypeID == "GOAL_EXPLORE" {
			goals = append(goals, g)
		}
	}
	if len(goals) < 2 {
		t.Fatal("capture lacks consecutive exploration goals")
	}
	d, _ := policies.Goal(goals[0].TypeID)
	read, e := trial.beginHumanExploreRun(ref)
	if e != nil {
		t.Fatal(e)
	}
	for _, g := range goals[:2] {
		a, e := read(g, d)
		if e != nil {
			t.Fatal(e)
		}
		fresh, e := trial.beginHumanExploreRun(ref)
		if e != nil {
			t.Fatal(e)
		}
		want, e := fresh(g, d)
		if e != nil || !reflect.DeepEqual(a, want) {
			t.Fatal("different decision", e)
		}
	}
	separate := testing.AllocsPerRun(2, func() {
		one, e := trial.beginHumanExploreRun(ref)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := one(goals[0], d); e != nil {
			t.Fatal(e)
		}
	})
	n := testing.AllocsPerRun(2, func() {
		if _, e := read(goals[0], d); e != nil {
			t.Fatal(e)
		}
	})
	t.Logf("allocations per goal: separately admitted %.0f, contiguous read %.0f", separate, n)
	if n > separate/20 {
		t.Fatalf("revalidated scheduler within one private read: %.0f allocations", n)
	}
	ref.EventSerial++
	if _, e := trial.beginHumanExploreRun(ref); e == nil {
		t.Fatal("accepted wrong event")
	}
}
