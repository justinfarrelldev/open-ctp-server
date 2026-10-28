package retail

import "testing"

func governorBuildFixture() CityBuildInput {
	input := governorDemandFixture()
	demand, err := ComputeUnitDemand(input)
	if err != nil {
		panic(err)
	}
	city := GovernorBuildContext{Robot: true, AdjacentOcean: true, TransportProductionLevel: .5, SettlerProductionLevel: .5}
	for _, unit := range input.Units {
		city.Availability = append(city.Availability, BuildAvailability{ID: unit.ID, Player: unit.PlayerCanBuild, City: true})
	}
	return CityBuildInput{Inventory: input, Demand: demand, City: city, Buildings: []BuildAvailability{{ID: "building", City: true}}, Wonders: []BuildAvailability{{ID: "busy-wonder", City: true, BeingBuilt: true}, {ID: "wonder", City: true}}, CanInfrastructure: true, CanCapitalization: true}
}
func buildList(ids ...string) *GovernorBuildList { return &GovernorBuildList{Items: ids} }

// Purpose: ComputeNextBuildItem follows sequence-element order, not priority
// scores across categories. Each ordinary build-list branch is exclusive; the
// AllUnit clause is a separate if and can fall through to a building clause.
// Source: ai/CityManagement/governor.cpp:ComputeNextBuildItem.
func TestGovernorBuildSequenceElementDispatch(t *testing.T) {
	for _, tc := range []struct {
		name     string
		element  BuildSequenceElement
		kind, id string
	}{
		{"all-units", BuildSequenceElement{AllUnits: true}, "unit", "offense"},
		{"garrison", BuildSequenceElement{Garrison: true}, "unit", "defense"},
		{"building", BuildSequenceElement{Buildings: buildList("building")}, "building", "building"},
		{"wonder", BuildSequenceElement{Wonders: buildList("busy-wonder", "wonder")}, "wonder", "wonder"},
		{"freight", BuildSequenceElement{Freight: true}, "unit", "freight"},
		{"infrastructure", BuildSequenceElement{Infrastructure: true}, "infrastructure", ""},
		{"capitalization", BuildSequenceElement{Capitalization: true}, "capitalization", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := governorBuildFixture()
			input.Elements = []BuildSequenceElement{tc.element}
			got, err := ChooseNextBuild(input)
			if err != nil || got.Kind != tc.kind || got.ItemID != tc.id || got.Fallback {
				t.Fatalf("build=%+v %v want=%s,%s", got, err, tc.kind, tc.id)
			}
		})
	}
}

func TestGovernorBuildBranchPrecedenceAndFullCity(t *testing.T) {
	// Purpose: city_full gates unit/garrison, not buildings or continuous projects.
	// Garrison failure suppresses the same element's else-if building; AllUnits
	// failure does not. Preserve present-empty versus absent list references.
	input := governorBuildFixture()
	input.Elements = []BuildSequenceElement{{Garrison: true, Buildings: buildList("building")}, {Capitalization: true}}
	input.City.GarrisonComplete = true
	got, err := ChooseNextBuild(input)
	if err != nil || got.Kind != "capitalization" {
		t.Fatalf("garrison else-if fallthrough=%+v %v", got, err)
	}
	input.Elements[0].Garrison = false
	input.Elements[0].AllUnits = true
	for i := range input.Demand.Roles {
		input.Demand.Roles[i].Desired = 0
		input.Demand.Roles[i].Maximum = 0
	}
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "building" {
		t.Fatalf("AllUnits independent branch=%+v %v", got, err)
	}
	input = governorBuildFixture()
	input.Full = true
	input.Elements = []BuildSequenceElement{{AllUnits: true, Garrison: true, Buildings: buildList("building")}}
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "building" {
		t.Fatalf("full-city building=%+v %v", got, err)
	}
	input.Elements = []BuildSequenceElement{{Buildings: buildList(), Wonders: buildList("wonder")}, {Infrastructure: true}}
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "infrastructure" {
		t.Fatalf("present-empty building became absent=%+v %v", got, err)
	}
}

func TestGovernorBuildDefenseFallbackIsLegallyBounded(t *testing.T) {
	// Purpose: source's final defense fallback can select unavailable/overflowing
	// unit production. Return no choice when no legal fallback, and never invent a
	// unit or ignore city-full merely because the configured sequence exhausted.
	input := governorBuildFixture()
	got, err := ChooseNextBuild(input)
	if err != nil || got.Kind != "unit" || got.ItemID != "defense" || !got.Fallback {
		t.Fatalf("defense fallback=%+v %v", got, err)
	}
	input.Full = true
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "" {
		t.Fatalf("full-city illegal fallback=%+v %v", got, err)
	}
	input.Full = false
	input.Demand.Roles[RoleDefense].BestID = ""
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "" {
		t.Fatalf("missing fallback invented unit=%+v %v", got, err)
	}
	input = governorBuildFixture()
	for i := range input.City.Availability {
		if input.City.Availability[i].ID == "defense" {
			input.City.Availability[i].City = false
		}
	}
	got, err = ChooseNextBuild(input)
	if err != nil || got.Kind != "" {
		t.Fatalf("unbuildable fallback=%+v %v", got, err)
	}
}

func TestGovernorBuildFreightAndContinuousAvailability(t *testing.T) {
	// Purpose: freight requires positive desired demand; unsupported continuous
	// projects move to the next element. Every suggestion remains command-gated.
	input := governorBuildFixture()
	input.Elements = []BuildSequenceElement{{Freight: true}, {Infrastructure: true}, {Capitalization: true}}
	input.Demand.Roles[RoleFreight].Desired = 0
	input.CanInfrastructure = false
	got, err := ChooseNextBuild(input)
	if err != nil || got.Kind != "capitalization" {
		t.Fatalf("freight/project availability=%+v %v", got, err)
	}
	input.Elements = []BuildSequenceElement{{Buildings: buildList("missing")}}
	if _, err := ChooseNextBuild(input); err == nil {
		t.Fatal("broken build list accepted")
	}
}
