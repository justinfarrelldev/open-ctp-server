package ai

import (
	"context"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNormalGovernorStaticClosureRejectsWidenedSourceCountsAndMalformedLists(t *testing.T) {
	ctx := context.Background()
	program := governorBuildProgram(t, false)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"desired-width", "garrison-width", "empty-list-ref", "malformed-sequence-list", "nonfinite-support"} {
		t.Run(kind, func(t *testing.T) {
			snapshot, err := snapshotGovernorCityPolicy(policy)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "desired-width":
				snapshot.Demand.Roles[retail.RoleSpecial].DesiredCount = math.MaxInt64
			case "garrison-width":
				snapshot.Demand.Roles[retail.RoleDefense].GarrisonPerCity = math.MinInt64
			case "empty-list-ref":
				snapshot.Demand.Roles[retail.RoleAir].Units = []string{""}
			case "malformed-sequence-list":
				snapshot.Sequences[0].Elements[0].Buildings.Items = []string{""}
			case "nonfinite-support":
				snapshot.Demand.UnitSupportPercent = math.Inf(1)
			}
			if _, err := restoreGovernorCityPolicy(snapshot); err == nil {
				t.Fatal("saved native source closure admitted invalid field", kind)
			}
		})
	}
}
