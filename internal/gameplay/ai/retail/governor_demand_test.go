package retail

import (
	"math"
	"testing"
)

func governorDemandFixture() GovernorDemandInput {
	in := GovernorDemandInput{TotalProduction: 100, CityLimit: 4, NeededFreight: 7, NeededTransport: 2}
	in.Policy.UnitSupportPercent = .5
	names := []string{"air", "sea", "freight", "special", "sea-transport", "air-transport", "settler", "ranged", "offense", "defense"}
	for i, name := range names {
		in.Units = append(in.Units, GovernorUnit{ID: name, PlayerCanBuild: true, ShieldCost: 10, ShieldHunger: 1, FreightPerUnit: 3})
		in.Policy.Roles[i].Units = []string{name}
	}
	in.Units[0].ShieldHunger = 3
	in.Units[1].ShieldCost = 20
	in.Units[1].ShieldHunger = 4
	in.Units[7].PlayerCanBuild = false
	in.Units[8].ShieldCost = 30
	in.Units[8].ShieldHunger = 4
	in.Units[9].ShieldCost = 40
	in.Units[9].ShieldHunger = 6
	for role, share := range map[UnitRole]float64{RoleAir: .1, RoleSea: .2, RoleRanged: .1, RoleOffense: .3, RoleDefense: .3} {
		in.Policy.Roles[role].SupportPercent = share
	}
	in.Policy.Roles[RoleSpecial].DesiredCount = 2
	in.Policy.Roles[RoleSeaTransport].DesiredCount = 1
	in.Policy.Roles[RoleAirTransport].DesiredCount = 2
	in.Policy.Roles[RoleSettler].DesiredCount = 2
	for _, role := range []UnitRole{RoleRanged, RoleOffense, RoleDefense} {
		in.Policy.Roles[role].GarrisonPerCity = 1
	}
	for _, name := range []string{"sea", "freight", "special", "sea-transport", "air-transport", "settler", "offense", "offense"} {
		in.Owned = append(in.Owned, GovernorOwnedUnit{ID: name + string(rune('a'+len(in.Owned))), TypeID: name})
	}
	in.Cities = []GovernorCity{{ID: "c1", QueueUnitID: "air", GarrisonUnitTypeIDs: []string{"offense"}}, {ID: "c2"}}
	return in
}

// Purpose: literal source enum ordinals control carry-forward support and early
// build-category preference. Do not reorder roles by name or by production cost.
// Source: governor.h:BUILD_UNIT_LIST and ComputeDesiredUnits.
func TestGovernorUnitDemandExactSourceArithmetic(t *testing.T) {
	wantRoles := []UnitRole{RoleAir, RoleSea, RoleFreight, RoleSpecial, RoleSeaTransport, RoleAirTransport, RoleSettler, RoleRanged, RoleOffense, RoleDefense}
	for i, role := range wantRoles {
		if int(role) != i {
			t.Fatalf("source role ordinal=%d want %d", role, i)
		}
	}
	got, err := ComputeUnitDemand(governorDemandFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role                                UnitRole
		maximum, desired, garrison, missing int64
		best                                string
	}{
		{RoleAir, 1, 0, 0, 0, "air"}, {RoleSea, 3, 2, 0, 0, "sea"}, {RoleFreight, 0, 2, 0, 0, "freight"},
		{RoleSpecial, 0, 1, 0, 0, "special"}, {RoleSeaTransport, 0, 2, 0, 0, "sea-transport"}, {RoleAirTransport, 0, 0, 0, 0, "air-transport"},
		{RoleSettler, 2, 1, 0, 0, "settler"}, {RoleRanged, 0, 0, 1, 2, ""}, {RoleOffense, 5, 3, 1, 1, "offense"}, {RoleDefense, 2, 2, 1, 2, "defense"},
	} {
		actual := got.Roles[tc.role]
		if actual.Maximum != tc.maximum || actual.Desired != tc.desired || actual.PerCityGarrison != tc.garrison || actual.GarrisonMissing != tc.missing || actual.BestID != tc.best {
			t.Fatalf("role=%d demand=%+v want=%+v", tc.role, actual, tc)
		}
	}
	if got.MaximumShieldCost != 300 || got.CurrentShieldCost != 90 || got.CurrentCounts["air"] != 1 || got.GarrisonComplete["c1"] || got.GarrisonComplete["c2"] {
		t.Fatalf("global demand=%+v", got)
	}
}

func TestGovernorUnitDemandRoundingFreeSupportAndSignedCounts(t *testing.T) {
	// Purpose: both floating assignments truncate BEFORE support carries. Hunger
	// division is source INTEGER division before floor, including negative input;
	// free-support units leave the pool available to the next category.
	in := GovernorDemandInput{TotalProduction: 11}
	in.Policy.UnitSupportPercent = .5
	in.Units = []GovernorUnit{{ID: "a", PlayerCanBuild: true, ShieldHunger: 3}, {ID: "s", PlayerCanBuild: true, ShieldHunger: 1}}
	in.Policy.Roles[RoleAir] = UnitRolePolicy{Units: []string{"a"}, SupportPercent: .5}
	in.Policy.Roles[RoleSea] = UnitRolePolicy{Units: []string{"s"}, SupportPercent: .5}
	got, err := ComputeUnitDemand(in)
	if err != nil || got.Roles[RoleAir].Maximum != 0 || got.Roles[RoleSea].Maximum != 4 {
		t.Fatalf("assignment truncation=%+v %v", got, err)
	}
	in.TotalProduction = -10
	in.Policy.Roles[RoleAir].SupportPercent = 1
	in.Policy.Roles[RoleSea].SupportPercent = 0
	got, err = ComputeUnitDemand(in)
	if err != nil || got.Roles[RoleAir].Maximum != -1 || got.Roles[RoleSea].Maximum != -2 {
		t.Fatalf("signed integer divide=%+v %v", got, err)
	}
	in.TotalProduction = 10
	in.Policy.UnitSupportPercent = 1
	in.Units[0].ShieldHunger = 0
	in.Policy.Roles[RoleAir].SupportPercent = .5
	in.Policy.Roles[RoleSea].SupportPercent = .5
	got, err = ComputeUnitDemand(in)
	if err != nil || got.Roles[RoleAir].Maximum != 5 || got.Roles[RoleSea].Maximum != 10 {
		t.Fatalf("free support carry=%+v %v", got, err)
	}
}

func TestGovernorDemandQueueHeadsAndMissingSettlerAreSafe(t *testing.T) {
	// Purpose: only the unit queue head counts as under construction, best-type
	// absence must not index currentCounts[-1], and a reached city threshold may
	// leave a signed negative settler maximum rather than an invented unsigned cap.
	in := governorDemandFixture()
	in.Units[RoleSettler].PlayerCanBuild = false
	got, err := ComputeUnitDemand(in)
	if err != nil || got.Roles[RoleSettler].BestID != "" || got.Roles[RoleSettler].Desired != 0 || got.Roles[RoleSettler].Maximum != 0 {
		t.Fatalf("missing settler=%+v %v", got, err)
	}
	in = governorDemandFixture()
	in.CityLimit = 1
	got, err = ComputeUnitDemand(in)
	if err != nil || got.Roles[RoleSettler].Maximum != -1 || got.Roles[RoleSettler].Desired != 1 {
		t.Fatalf("signed city threshold=%+v %v", got, err)
	}
	in.Cities[0].QueueUnitID = "settler"
	got, err = ComputeUnitDemand(in)
	if err != nil || got.CurrentCounts["settler"] != 2 || got.Roles[RoleSettler].Desired != 0 || got.Roles[RoleSettler].Maximum != 0 {
		t.Fatalf("queued settler double-build=%+v %v", got, err)
	}
}

func TestGovernorDemandSameUnitCanFillMultipleGarrisonRoles(t *testing.T) {
	// Purpose: source independently decrements offense/defense/ranged shortages,
	// not else-if. A unit present in all three chosen lists satisfies all three.
	in := GovernorDemandInput{Cities: []GovernorCity{{ID: "c", GarrisonUnitTypeIDs: []string{"one"}}}, Units: []GovernorUnit{{ID: "one", PlayerCanBuild: true, ShieldHunger: 1}}}
	for _, role := range []UnitRole{RoleOffense, RoleDefense, RoleRanged} {
		in.Policy.Roles[role] = UnitRolePolicy{Units: []string{"one"}, GarrisonPerCity: 1}
	}
	got, err := ComputeUnitDemand(in)
	if err != nil || !got.GarrisonComplete["c"] {
		t.Fatalf("independent garrison roles=%+v %v", got, err)
	}
	for _, role := range []UnitRole{RoleOffense, RoleDefense, RoleRanged} {
		if got.Roles[role].GarrisonMissing != 0 {
			t.Fatal("garrison role treated exclusively")
		}
	}
}

func TestGovernorDemandRejectsInvalidReferencesAndArithmetic(t *testing.T) {
	// Purpose: malformed list/city/roster/freight/support cannot cause an invalid
	// database index, divide by zero or overflowing desired-unit count.
	for _, mutate := range []func(*GovernorDemandInput){
		func(in *GovernorDemandInput) { in.Policy.UnitSupportPercent = math.NaN() },
		func(in *GovernorDemandInput) { in.Policy.UnitSupportPercent = math.MaxFloat64 },
		func(in *GovernorDemandInput) { in.Units[RoleFreight].FreightPerUnit = 0 },
		func(in *GovernorDemandInput) { in.Policy.Roles[RoleSea].Units = []string{"missing"} },
		func(in *GovernorDemandInput) { in.Owned = append(in.Owned, in.Owned[0]) },
		func(in *GovernorDemandInput) { in.Cities = append(in.Cities, in.Cities[0]) },
	} {
		in := governorDemandFixture()
		mutate(&in)
		if _, err := ComputeUnitDemand(in); err == nil {
			t.Fatal("invalid governor demand admitted")
		}
	}
}
