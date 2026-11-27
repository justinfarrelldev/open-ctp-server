package engine

import (
	"math"
	"reflect"
	"testing"
)

// Walk the actual Explore model, including callback, strategy and strength.
// A new field must participate before its old copy can be shared.
func TestSimpleGoalCopyKeyCoversAllExploreFields(t *testing.T) {
	a := NativeSourceGoal{Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}}
	b := a
	b.Evaluation = &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}
	var visit func(reflect.Value, string)
	visit = func(v reflect.Value, path string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				visit(v.Field(i), path+"."+v.Type().Field(i).Name)
			}
			return
		case reflect.String:
			v.SetString("changed")
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Int, reflect.Int32, reflect.Int64:
			v.SetInt(1)
		case reflect.Uint, reflect.Uint64, reflect.Uint32:
			v.SetUint(1)
		case reflect.Float64:
			v.SetFloat(math.Copysign(0, -1))
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		default:
			t.Fatalf("unreviewed %s: %v", path, v.Type())
		}
		if sameSimpleGoalInput(a, b) {
			t.Errorf("omitted %s", path)
		}
		v.SetZero()
	}
	visit(reflect.ValueOf(b.Evaluation.Explore).Elem(), "Explore")
}

func TestSnapshotRetainsOnlyExactExploreGoalCopies(t *testing.T) {
	s := nativeSourceCallbackCopyFixture()
	slots := s.NativeSourceTurn.Scheduler.Slots
	seed := slots[0]
	slots = make([]NativeSourceSchedulerSlot, 32)
	for i := range slots {
		slots[i] = cloneNativeSourceSchedulerSlot(seed)
	}
	s.NativeSourceTurn.Scheduler.Slots = slots
	g := &slots[0].Goals[0]
	g.SettlementValue = nil
	g.Evaluation = &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Version: "explore"}}
	g.Evaluation.Explore.Strategy.Overlays = []string{"strategy"}
	slots[0].Goals = append(slots[0].Goals, *g)
	var a, b BatchStateSnapshot
	var err error
	a.state, err = a.copyLocalState(s, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	slots[0].Goals[1].X++
	b.state, err = b.copyLocalState(s, &participantPublication{base: &a})
	if err != nil {
		t.Fatal(err)
	}
	x := a.state.NativeSourceTurn.Scheduler.Slots[0].Goals
	y := b.state.NativeSourceTurn.Scheduler.Slots[0].Goals
	if x[0].Evaluation != y[0].Evaluation || y[1].X != slots[0].Goals[1].X || &x[0] == &y[0] {
		t.Fatal("expected an isolated edited list with unchanged private Explore evidence")
	}
	orig := slots[0].Goals[0].Evaluation
	orig.Explore.Strategy.Overlays[0] = "changed"
	if y[0].Evaluation.Explore.Strategy.Overlays[0] != "strategy" {
		t.Fatal("retained producer alias")
	}
	orig.Explore.Strategy.Overlays[0] = "strategy"
	orig.Explore.NeededWitness.Value = math.Copysign(0, -1)
	var c BatchStateSnapshot
	c.state, err = c.copyLocalState(s, &participantPublication{base: &b})
	ref, e := copyAndNormalizeState(s)
	if e != nil || err != nil || !sameActorStorage(reflect.ValueOf(c.state), reflect.ValueOf(ref)) {
		t.Fatal("signed-zero successor differs from independent copy", err, e)
	}
}
