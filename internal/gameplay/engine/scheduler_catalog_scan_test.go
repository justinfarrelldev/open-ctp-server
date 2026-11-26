package engine

import (
	"strings"
	"testing"
)

func TestSchedulerCatalogScanPreservesTargetNamespaces(t *testing.T) {
	_, r := nativeSchedulerWorkCapture(t)
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	scan := newSchedulerCatalogScan(program)
	ids := append(program.RecordIDs("Goal"), "unknown", strings.ToLower("GOAL_EXPLORE"))
	kinds := []NativeSourceCallbackKind{NativeSourceCallbackExploreTargets, NativeSourceCallbackMiscTargets, NativeSourceCallbackSettleTargets, NativeSourceCallbackCreateCityGoals, "other"}
	for _, id := range ids {
		row, ok := program.RecordView("Goal", id)
		targets := row.Values("TargetType")
		_, city := nativeOwnerCityGoalDefinition(program, id)
		u := scan.unrankedTarget(id)
		if u.known != ok || u.unexplored != (len(targets) == 1 && targets[0] == "Unexplored") || u.city != city {
			t.Fatal("unranked catalog", id)
		}
		for _, kind := range kinds {
			want, valid := nativePositionGoalDefinition(program, id, kind)
			got, bound := scan.position(id, kind)
			if bound != valid || got.Ordinal != want.Ordinal || got.ID != want.ID {
				t.Fatal("position catalog", id, kind)
			}
		}
	}
	if n := testing.AllocsPerRun(3, func() {
		for _, id := range ids {
			scan.unrankedTarget(id)
			for _, kind := range kinds {
				scan.position(id, kind)
			}
		}
	}); n != 0 {
		t.Fatalf("static lookups allocated %.0f times per sweep", n)
	}
}
