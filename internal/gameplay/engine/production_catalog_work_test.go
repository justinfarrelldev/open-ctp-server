package engine

import (
	"reflect"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestProductionCandidateIDsPrepareOncePerImmutableInspector(t *testing.T) {
	inspector := &Inspector{runtime: &rules.RuntimeRules{Units: []rules.RuntimeUnitDefinition{{ID: "z-unit"}, {ID: "duplicate"}}, Production: []rules.RuntimeProduction{{ID: "a-building"}, {ID: "duplicate"}}}}
	want := []string{"a-building", "duplicate", "z-unit"}
	if got := inspector.productionCandidateIDs(); !reflect.DeepEqual(got, want) {
		t.Fatal("catalogue IDs/order changed", got, want)
	}
	if allocations := testing.AllocsPerRun(20, func() { _ = inspector.productionCandidateIDs() }); allocations != 0 {
		t.Fatal("same immutable candidate catalogue rebuilt", allocations)
	}
	fresh := &Inspector{runtime: inspector.runtime}
	var group sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if got := fresh.productionCandidateIDs(); !reflect.DeepEqual(got, want) {
				t.Error("concurrent catalogue changed", got, want)
			}
		}()
	}
	group.Wait()
}
