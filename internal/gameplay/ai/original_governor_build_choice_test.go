package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Static strategy/list/sequence closure -> native category/item selector. Owned
// economy/ranks/buildability remain explicit source inputs, not global lookups.
func TestOriginalGovernorBoundChoiceUsesActiveSequenceAndRoleRatherThanCallerPolicy(t *testing.T) {
	p := governorBuildProgram(t, false)
	active, _ := p.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, active)
	if err != nil {
		t.Fatal(err)
	}
	input := retail.CityBuildInput{Inventory: retail.GovernorDemandInput{Units: []retail.GovernorUnit{{ID: "U0", ShieldCost: 5}, {ID: "U1", ShieldCost: 10}}}, City: retail.GovernorBuildContext{Robot: true, AdjacentOcean: true, Availability: []retail.BuildAvailability{{ID: "U0", Player: true, City: true}, {ID: "U1", Player: true, City: true}}}, Buildings: []retail.BuildAvailability{{ID: "B0", Player: true, City: true}, {ID: "B1", Player: true, City: true}}, Wonders: []retail.BuildAvailability{{ID: "W0", Player: true, City: true}}}
	input.Demand.Roles[retail.RoleAir] = retail.UnitRoleDemand{BestID: "U1", Desired: 2}
	input.Demand.Roles[retail.RoleDefense] = retail.UnitRoleDemand{BestID: "U0", Desired: 5}
	input.Elements = []retail.BuildSequenceElement{{Capitalization: true}}
	input.CanCapitalization = true
	choice, err := policy.ChooseCityBuild(input, retail.CityRanks{Production: .5})
	if err != nil || choice.SequenceID != "S0" || choice.Choice.Kind != "unit" || choice.Choice.ItemID != "U0" || choice.Choice.Role != retail.RoleDefense {
		t.Fatalf("native pinned policy/typed maximum demand category was replaced by caller or stale role %+v/%v", choice, err)
	}
	choice, err = policy.ChooseCityBuild(input, retail.CityRanks{Production: .8})
	if err != nil || choice.SequenceID != "S1" || choice.Choice.Kind != "building" || choice.Choice.ItemID != "B0" {
		t.Fatalf("source prioritized build sequence lost %+v/%v", choice, err)
	}
}
