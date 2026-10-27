package retail

import "testing"

// Purpose: GetNeededUnitType uses cost*DESIRED for normal roles, settler cost*
// MAXIMUM, strict production-ratio thresholds and original enum order. It does
// not choose greatest unit stat, shortest build time or alphabetically first.
func TestGovernorNeededUnitSourceRoleAndThreshold(t *testing.T) {
	input := governorDemandFixture()
	demand, err := ComputeUnitDemand(input)
	if err != nil {
		t.Fatal(err)
	}
	context := GovernorBuildContext{Robot: true, AdjacentOcean: true, TransportProductionLevel: .5, SettlerProductionLevel: .5}
	for _, unit := range input.Units {
		context.Availability = append(context.Availability, BuildAvailability{ID: unit.ID, Player: unit.PlayerCanBuild, City: true})
	}
	choice, err := ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "offense" || choice.Role != RoleOffense {
		t.Fatalf("normal production=%+v %v", choice, err)
	}
	context.TransportProductionLevel = .2
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "sea-transport" || choice.Role != RoleSeaTransport {
		t.Fatalf("early transport=%+v %v", choice, err)
	}
	context.AdjacentOcean = false
	context.SettlerProductionLevel = .2
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "settler" {
		t.Fatalf("landlocked/settler=%+v %v", choice, err)
	}
	context.Robot = false
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "offense" {
		t.Fatalf("human governor built special category=%+v %v", choice, err)
	}
	context.Robot = true
	context.AdjacentOcean = true
	context.TransportProductionLevel = .3
	context.SettlerProductionLevel = .3
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "offense" {
		t.Fatalf("strict ratio equality=%+v %v", choice, err)
	}
}

func TestGovernorNeededUnitCityFallbackAndZeroCostRatio(t *testing.T) {
	// Purpose: choose a role FIRST, then reverse-scan that same list if the city
	// cannot build its empire-best unit. Zero maximum shield-cost avoids a divide
	// by zero while preserving source positive/zero numerator comparison semantics.
	input := governorDemandFixture()
	input.Units = append(input.Units, GovernorUnit{ID: "older-offense", PlayerCanBuild: true, ShieldCost: 5})
	input.Policy.Roles[RoleOffense].Units = []string{"older-offense", "offense"}
	demand, err := ComputeUnitDemand(input)
	if err != nil {
		t.Fatal(err)
	}
	context := GovernorBuildContext{Robot: true, AdjacentOcean: true, TransportProductionLevel: 1, SettlerProductionLevel: 1}
	for _, unit := range input.Units {
		context.Availability = append(context.Availability, BuildAvailability{ID: unit.ID, Player: unit.PlayerCanBuild, City: unit.ID != "offense"})
	}
	choice, err := ChooseNeededUnit(input, demand, context)
	if err != nil || choice.UnitID != "older-offense" || choice.Role != RoleOffense {
		t.Fatalf("same-list fallback=%+v %v", choice, err)
	}
	demand.MaximumShieldCost = 0
	demand.CurrentShieldCost = 1
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.Role != RoleSeaTransport {
		t.Fatalf("positive/zero ratio=%+v %v", choice, err)
	}
	demand.CurrentShieldCost = 0
	choice, err = ChooseNeededUnit(input, demand, context)
	if err != nil || choice.Role != RoleOffense {
		t.Fatalf("zero/zero does not pass threshold=%+v %v", choice, err)
	}
}

func TestGovernorGarrisonProductionLocalAndEmpire(t *testing.T) {
	// Purpose: incomplete cities fill their OWN shortage using per-city counts;
	// complete cities optionally fill empire missing counts. Source iterates ranged,
	// offense, defense and keeps first equal production weight.
	input := governorDemandFixture()
	demand, err := ComputeUnitDemand(input)
	if err != nil {
		t.Fatal(err)
	}
	context := GovernorBuildContext{Robot: true, GarrisonUnitTypeIDs: []string{"offense"}}
	for _, unit := range input.Units {
		context.Availability = append(context.Availability, BuildAvailability{ID: unit.ID, Player: unit.PlayerCanBuild, City: true})
	}
	choice, err := ChooseGarrisonUnit(input, demand, context)
	if err != nil || choice.UnitID != "defense" {
		t.Fatalf("own garrison=%+v %v", choice, err)
	}
	context.GarrisonComplete = true
	choice, err = ChooseGarrisonUnit(input, demand, context)
	if err != nil || choice.UnitID != "" {
		t.Fatalf("complete/no exports=%+v %v", choice, err)
	}
	context.GarrisonOtherCities = true
	choice, err = ChooseGarrisonUnit(input, demand, context)
	if err != nil || choice.UnitID != "defense" {
		t.Fatalf("empire garrison=%+v %v", choice, err)
	}
}

// Purpose: matching sequence uses priority, source metric precedence, inclusive
// windows and last equal-priority match. A later DEFAULT is fallback-only. Empty
// sequences return no choice rather than index -1; a nonmatching nonempty list
// falls back to its last record, as the source does.
func TestGovernorBuildSequenceSourceMatching(t *testing.T) {
	top, bottom := .2, .1
	rules := []BuildSequenceRule{{SequenceID: "default", Criteria: CityDefault}, {SequenceID: "prod", Priority: 2, Criteria: CityProduction, Top: &top}, {SequenceID: "growth", Priority: 2, Criteria: CityGrowth, Bottom: &bottom}, {SequenceID: "later-default", Priority: 99, Criteria: CityDefault}}
	ranks := CityRanks{Production: .8, Growth: .1}
	got, err := SelectBuildSequence(rules, ranks)
	if err != nil || got != "growth" {
		t.Fatalf("equal priority/later match=%q %v", got, err)
	}
	ranks.Growth = .2
	got, err = SelectBuildSequence(rules, ranks)
	if err != nil || got != "prod" {
		t.Fatalf("inclusive top boundary=%q %v", got, err)
	}
	ranks = CityRanks{Production: .1, Growth: .99}
	rules = rules[:2]
	rules[1].Criteria = CityProduction | CityGrowth
	got, err = SelectBuildSequence(rules, ranks)
	if err != nil || got != "default" {
		t.Fatalf("metric precedence=%q %v", got, err)
	}
	got, err = SelectBuildSequence(rules[1:], ranks)
	if err != nil || got != "prod" {
		t.Fatalf("last-record fallback=%q %v", got, err)
	}
	got, err = SelectBuildSequence(nil, ranks)
	if err != nil || got != "" {
		t.Fatalf("empty sequence=%q %v", got, err)
	}
}

func TestGovernorBuildSequenceDefaultDoesNotReadStaleRank(t *testing.T) {
	// Purpose: GetMatchingSequence falls through with a stale/uninitialized rank
	// when a DEFAULT also has a window and an earlier winner exists. Treat DEFAULT
	// as fallback-only regardless of windows; do not inspect a prior metric value.
	top := 1.0
	got, err := SelectBuildSequence([]BuildSequenceRule{{SequenceID: "base", Criteria: CityDefault}, {SequenceID: "bad-default", Priority: 99, Criteria: CityDefault, Top: &top}}, CityRanks{})
	if err != nil || got != "base" {
		t.Fatalf("stale rank default=%q %v", got, err)
	}
}
