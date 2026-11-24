package ai

// Frozen WHOLE compiler, owned outputs and helpers from HEAD
// b17e16a694f5d1437098dee3e7ef18e3ceafcf25:original_governor_build.go.
// Only declaration/reference names and test imports differ. Never forward this
// reference through the extracted compiler or its clone/parsing helpers.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type headGovernorOriginalGovernorBuildSequence struct {
	ID       string
	Ordinal  int
	Elements []retail.BuildSequenceElement
}

// headGovernorOriginalGovernorBuildPolicy binds static policy only. Current native economic,
// own roster/queue/rank/build eligibility facts and ordinary commands stay outside
// this immutable program; unavailable facts are never invented by composition.
type headGovernorOriginalGovernorBuildPolicy struct {
	hash                         string
	demand                       retail.GovernorDemandPolicy
	sequences                    []headGovernorOriginalGovernorBuildSequence
	byID                         map[string]int
	sequenceRules                []retail.BuildSequenceRule
	transportLevel, settlerLevel float64
}

func (p *headGovernorOriginalGovernorBuildPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func (p *headGovernorOriginalGovernorBuildPolicy) DemandPolicy() retail.GovernorDemandPolicy {
	if p == nil {
		return retail.GovernorDemandPolicy{}
	}
	copy := p.demand
	for role := range copy.Roles {
		copy.Roles[role].Units = append([]string(nil), copy.Roles[role].Units...)
	}
	return copy
}
func (p *headGovernorOriginalGovernorBuildPolicy) ProductionLevels() (float64, float64) {
	if p == nil {
		return 0, 0
	}
	return p.transportLevel, p.settlerLevel
}
func headGovernorcloneGovernorSequence(sequence headGovernorOriginalGovernorBuildSequence) headGovernorOriginalGovernorBuildSequence {
	copy := sequence
	copy.Elements = append([]retail.BuildSequenceElement(nil), sequence.Elements...)
	for i := range copy.Elements {
		for _, target := range []**retail.GovernorBuildList{&copy.Elements[i].Buildings, &copy.Elements[i].Wonders} {
			if *target != nil {
				*target = &retail.GovernorBuildList{Items: append([]string(nil), (*target).Items...)}
			}
		}
	}
	return copy
}
func (p *headGovernorOriginalGovernorBuildPolicy) Sequence(id string) (headGovernorOriginalGovernorBuildSequence, bool) {
	if p == nil {
		return headGovernorOriginalGovernorBuildSequence{}, false
	}
	index, known := p.byID[strings.ToLower(id)]
	if !known {
		return headGovernorOriginalGovernorBuildSequence{}, false
	}
	return headGovernorcloneGovernorSequence(p.sequences[index]), true
}
func (p *headGovernorOriginalGovernorBuildPolicy) SequenceRules() []retail.BuildSequenceRule {
	if p == nil {
		return nil
	}
	copy := append([]retail.BuildSequenceRule(nil), p.sequenceRules...)
	for i := range copy {
		if copy[i].Top != nil {
			value := *copy[i].Top
			copy[i].Top = &value
		}
		if copy[i].Bottom != nil {
			value := *copy[i].Bottom
			copy[i].Bottom = &value
		}
	}
	return copy
}
func (p *headGovernorOriginalGovernorBuildPolicy) SelectSequence(ranks retail.CityRanks) (headGovernorOriginalGovernorBuildSequence, error) {
	if p == nil || len(p.sequences) == 0 {
		return headGovernorOriginalGovernorBuildSequence{}, fmt.Errorf("native governor sequences unavailable")
	}
	id, err := retail.SelectBuildSequence(p.sequenceRules, ranks)
	if err != nil {
		return headGovernorOriginalGovernorBuildSequence{}, err
	}
	if id == "" {
		// AI-012: no sequence rule is no choice, not DB[-1]/arbitrary record0.
		return headGovernorOriginalGovernorBuildSequence{}, nil
	}
	sequence, known := p.Sequence(id)
	if !known {
		return headGovernorOriginalGovernorBuildSequence{}, fmt.Errorf("native governor sequence reference unavailable")
	}
	return sequence, nil
}

type headGovernorOriginalGovernorBuildDecision struct {
	CatalogHash, SequenceID string
	SequenceOrdinal         int
	Choice                  retail.ProductionChoice
}

// ChooseCityBuild closes static composition into the native selector without
// permitting a caller's ad-hoc element list/thresholds/policy to override pins.
// Demand, ranks, economy and legality remain explicitly produced observations.
func (p *headGovernorOriginalGovernorBuildPolicy) ChooseCityBuild(input retail.CityBuildInput, ranks retail.CityRanks) (headGovernorOriginalGovernorBuildDecision, error) {
	sequence, err := p.SelectSequence(ranks)
	if err != nil {
		return headGovernorOriginalGovernorBuildDecision{}, err
	}
	result := headGovernorOriginalGovernorBuildDecision{CatalogHash: p.hash, SequenceID: sequence.ID, SequenceOrdinal: sequence.Ordinal, Choice: retail.ProductionChoice{Role: retail.UnitRoleCount}}
	if sequence.ID == "" {
		return result, nil
	}
	input.Inventory.Policy = p.DemandPolicy()
	input.Elements = sequence.Elements
	input.City.TransportProductionLevel = p.transportLevel
	input.City.SettlerProductionLevel = p.settlerLevel
	result.Choice, err = retail.ChooseNextBuild(input)
	if err != nil {
		return headGovernorOriginalGovernorBuildDecision{}, err
	}
	return result, nil
}
func headGovernorgovernorFieldPresent(field rules.RetailRawField, key string) bool {
	for _, child := range field.Fields {
		if strings.EqualFold(child.Key, key) {
			return true
		}
	}
	return false
}
func headGovernorgovernorPolicyFloat(raw, key string) (float64, error) {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("missing/invalid native governor %s", key)
	}
	return value, nil
}
func headGovernorgovernorPolicyCount(raw, key string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("missing/invalid native governor %s", key)
	}
	return value, nil
}
func headGovernorCompileOriginalGovernorBuildPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (result *headGovernorOriginalGovernorBuildPolicy, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if canceled := ctx.Err(); canceled != nil {
				result = nil
				err = canceled
			}
		}
	}()
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("governor binding requires context/pinned program/active strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("active governor strategy belongs to another catalog")
	}
	policy := &headGovernorOriginalGovernorBuildPolicy{hash: program.ContentHash(), byID: make(map[string]int)}
	scalarFloat := func(key string) (float64, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return 0, fmt.Errorf("active governor strategy lacks %s", key)
		}
		return headGovernorgovernorPolicyFloat(raw, key)
	}
	scalarCount := func(key string) (int64, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return 0, fmt.Errorf("active governor strategy lacks %s", key)
		}
		return headGovernorgovernorPolicyCount(raw, key)
	}
	if policy.demand.UnitSupportPercent, err = scalarFloat("UnitSupportPercent"); err != nil {
		return nil, err
	}
	if policy.transportLevel, err = scalarFloat("BuildTransportProductionLevel"); err != nil {
		return nil, err
	}
	if policy.settlerLevel, err = scalarFloat("BuildSettlerProductionLevel"); err != nil {
		return nil, err
	}
	roles := []struct {
		role                           retail.UnitRole
		list, percent, count, garrison string
	}{{retail.RoleAir, "AirUnitList", "AirUnitsPercent", "", ""}, {retail.RoleSea, "SeaUnitList", "SeaUnitsPercent", "", ""}, {retail.RoleFreight, "FreightUnitList", "", "", ""}, {retail.RoleSpecial, "SpecialUnitList", "", "SpecialUnitsCount", ""}, {retail.RoleSeaTransport, "SeaTransportUnitList", "", "SeaTransportUnitsCount", ""}, {retail.RoleAirTransport, "AirTransportUnitList", "", "AirTransportUnitsCount", ""}, {retail.RoleSettler, "SettlerUnitList", "", "SettlerUnitsCount", ""}, {retail.RoleRanged, "RangedUnitList", "RangedUnitsPercent", "", "RangedGarrisonCount"}, {retail.RoleOffense, "OffensiveUnitList", "OffensiveUnitsPercent", "", "OffensiveGarrisonCount"}, {retail.RoleDefense, "DefensiveUnitList", "DefensiveUnitsPercent", "", "DefensiveGarrisonCount"}}
	for _, source := range roles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, present := strategy.Scalar(source.list)
		record, known := program.Record("UnitBuildList", id)
		if !present || !known {
			return nil, fmt.Errorf("native governor list %s unavailable", source.list)
		}
		role := &policy.demand.Roles[source.role]
		role.Units = record.Record.Values("Unit")
		if source.percent != "" {
			if role.SupportPercent, err = scalarFloat(source.percent); err != nil {
				return nil, err
			}
		}
		if source.count != "" {
			if role.DesiredCount, err = scalarCount(source.count); err != nil {
				return nil, err
			}
		}
		if source.garrison != "" {
			if role.GarrisonPerCity, err = scalarCount(source.garrison); err != nil {
				return nil, err
			}
		}
	}
	sequences := program.Records("BuildListSequence")
	if len(sequences) == 0 {
		return nil, fmt.Errorf("native governor has no sequence database")
	}
	for _, source := range sequences {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sequence := headGovernorOriginalGovernorBuildSequence{ID: source.Record.ID, Ordinal: source.Ordinal}
		for _, field := range source.Record.Fields {
			if !strings.EqualFold(field.Key, "BuildListElement") {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			element := retail.BuildSequenceElement{AllUnits: field.HasFlag("AllUnitBuildList"), Garrison: field.HasFlag("GarrisonUnitBuildList"), Freight: field.HasFlag("Freight"), Infrastructure: field.HasFlag("Infrastructure"), Capitalization: field.HasFlag("Capitalization")}
			for _, reference := range []struct {
				key, kind, item string
				target          **retail.GovernorBuildList
			}{{"BuildingBuildList", "BuildingBuildList", "Building", &element.Buildings}, {"WonderBuildList", "WonderBuildList", "Wonder", &element.Wonders}} {
				if !headGovernorgovernorFieldPresent(field, reference.key) {
					continue
				}
				record, known := program.Record(reference.kind, field.FirstValue(reference.key))
				if !known {
					return nil, fmt.Errorf("native sequence list reference %s unavailable", reference.key)
				}
				*reference.target = &retail.GovernorBuildList{Items: record.Record.Values(reference.item)}
			}
			sequence.Elements = append(sequence.Elements, element)
		}
		policy.byID[strings.ToLower(sequence.ID)] = len(policy.sequences)
		policy.sequences = append(policy.sequences, sequence)
	}
	for _, source := range strategy.Elements("BuildListSequenceElement") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := source.FirstValue("BuildListSequence")
		if _, known := policy.byID[strings.ToLower(id)]; !known {
			return nil, fmt.Errorf("active governor sequence reference unavailable")
		}
		priority, err := strconv.ParseInt(source.FirstValue("Priority"), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid native build sequence priority")
		}
		rule := retail.BuildSequenceRule{SequenceID: id, Priority: int32(priority)}
		for _, flag := range []struct {
			key string
			bit retail.CityCriteria
		}{{"ProductionCities", retail.CityProduction}, {"GrowthCities", retail.CityGrowth}, {"CommerceCities", retail.CityCommerce}, {"HappyCities", retail.CityHappiness}, {"ThreatenedCities", retail.CityThreat}, {"PowerCities", retail.CityPower}, {"Default", retail.CityDefault}} {
			if source.HasFlag(flag.key) {
				rule.Criteria |= flag.bit
			}
		}
		for _, bound := range []struct {
			key    string
			target **float64
		}{{"Top", &rule.Top}, {"Bottom", &rule.Bottom}} {
			if headGovernorgovernorFieldPresent(source, bound.key) {
				value, err := headGovernorgovernorPolicyFloat(source.FirstValue(bound.key), bound.key)
				if err != nil {
					return nil, err
				}
				*bound.target = &value
			}
		}
		policy.sequenceRules = append(policy.sequenceRules, rule)
	}
	if _, err := retail.SelectBuildSequence(policy.sequenceRules, retail.CityRanks{}); err != nil {
		return nil, err
	}
	return policy, nil
}

func governorEquivalentValue(t *testing.T, label string, got, want any) {
	t.Helper()
	a, ae := json.Marshal(got)
	b, be := json.Marshal(want)
	if ae != nil || be != nil || string(a) != string(b) {
		t.Fatalf("%s mismatch\ngot %s/%v\nwant %s/%v", label, a, ae, b, be)
	}
}
func governorErrorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func assertSharedGovernorEquivalent(t *testing.T, ctx context.Context, p *rules.OriginalAIProgram, active *rules.OriginalAIEffectiveRecord) {
	t.Helper()
	old, oe := headGovernorCompileOriginalGovernorBuildPolicy(ctx, p, active)
	shared, se := governorpolicy.CompileOriginalGovernorBuildPolicy(ctx, p, active)
	adapter, ae := CompileOriginalGovernorBuildPolicy(ctx, p, active)
	if governorErrorText(oe) != governorErrorText(se) || governorErrorText(oe) != governorErrorText(ae) {
		t.Fatalf("compiler errors old=%v shared=%v adapter=%v", oe, se, ae)
	}
	if oe != nil {
		if old != nil || shared != nil || adapter != nil {
			t.Fatal("error exposed partial policy")
		}
		return
	}
	if shared.CatalogHash() != old.CatalogHash() || adapter.CatalogHash() != old.CatalogHash() {
		t.Fatal("catalog pin changed")
	}
	governorEquivalentValue(t, "shared owned demand preserves HEAD representation", shared.DemandPolicy(), old.demand)
	governorEquivalentValue(t, "adapter demand", adapter.DemandPolicy(), old.DemandPolicy())
	if a, b := shared.ProductionLevels(); a != old.transportLevel || b != old.settlerLevel {
		t.Fatal("shared thresholds changed")
	}
	if a, b := adapter.ProductionLevels(); a != old.transportLevel || b != old.settlerLevel {
		t.Fatal("adapter thresholds changed")
	}
	if !reflect.DeepEqual(adapter.byID, old.byID) || !reflect.DeepEqual(adapter.sequenceRules, old.sequenceRules) || !reflect.DeepEqual(adapter.demand, old.demand) {
		t.Fatal("legacy private representation changed")
	}
	governorEquivalentValue(t, "all sequences", shared.Sequences(), old.sequences)
	governorEquivalentValue(t, "adapter private sequences", adapter.sequences, old.sequences)
	governorEquivalentValue(t, "sequence rules", shared.SequenceRules(), old.SequenceRules())
	for _, s := range old.sequences {
		a, ak := shared.Sequence(strings.ToLower(s.ID))
		b, bk := adapter.Sequence(strings.ToLower(s.ID))
		if !ak || !bk {
			t.Fatal("case-insensitive sequence missing")
		}
		want, _ := old.Sequence(s.ID)
		governorEquivalentValue(t, "shared sequence", a, want)
		governorEquivalentValue(t, "adapter sequence", b, want)
	}
	if _, known := shared.Sequence("missing"); known {
		t.Fatal("unknown sequence borrowed record zero")
	}
	inputs := []retail.CityBuildInput{{}, {
		Inventory: retail.GovernorDemandInput{Units: []retail.GovernorUnit{{ID: "U0", ShieldCost: 5}, {ID: "U1", ShieldCost: 10}}},
		City:      retail.GovernorBuildContext{Robot: true, AdjacentOcean: true, Availability: []retail.BuildAvailability{{ID: "U0", Player: true, City: true}, {ID: "U1", Player: true, City: true}}},
		Buildings: []retail.BuildAvailability{{ID: "B0", Player: true, City: true}, {ID: "B1", Player: true, City: true}},
		Wonders:   []retail.BuildAvailability{{ID: "W0", Player: true, City: true}}, CanCapitalization: true,
		Elements: []retail.BuildSequenceElement{{Capitalization: true}},
	}}
	inputs[1].Demand.Roles[retail.RoleAir] = retail.UnitRoleDemand{BestID: "U1", Desired: 2}
	inputs[1].Demand.Roles[retail.RoleDefense] = retail.UnitRoleDemand{BestID: "U0", Desired: 5}
	for _, rank := range []float64{0, .2, .5, .75, 1} {
		ranks := retail.CityRanks{Production: rank, Growth: rank, Commerce: rank, Happiness: rank, Threat: rank, Power: rank}
		want, we := old.SelectSequence(ranks)
		got, ge := shared.SelectSequence(ranks)
		adapt, ade := adapter.SelectSequence(ranks)
		if governorErrorText(we) != governorErrorText(ge) || governorErrorText(we) != governorErrorText(ade) {
			t.Fatal("selector error changed")
		}
		governorEquivalentValue(t, "selected shared", got, want)
		governorEquivalentValue(t, "selected adapter", adapt, want)
		for _, input := range inputs {
			want, we := old.ChooseCityBuild(input, ranks)
			got, ge := shared.ChooseCityBuild(input, ranks)
			adapt, ade := adapter.ChooseCityBuild(input, ranks)
			if governorErrorText(we) != governorErrorText(ge) || governorErrorText(we) != governorErrorText(ade) {
				t.Fatalf("choice error changed: %v/%v/%v", we, ge, ade)
			}
			governorEquivalentValue(t, "shared choice", got, want)
			governorEquivalentValue(t, "adapter choice", adapt, want)
		}
	}
}

func TestSharedGovernorPolicyWholeHEADSelectedInstallationStrategiesAndOverlays(t *testing.T) {
	p := selectedOriginalPolicyProgram(t)
	records := p.Records("Strategy")
	if len(records) != 28 {
		t.Fatalf("selected source strategy cohort changed: %d", len(records))
	}
	for _, record := range records {
		t.Run(record.Record.ID, func(t *testing.T) {
			for _, overlays := range [][]string{nil, {record.Record.ID}, {"STRATEGY_DEFENSE_VERY_HIGH", "STRATEGY_EXPLORE_NEAR"}, {"STRATEGY_EXPLORE_NEAR", "STRATEGY_DEFENSE_VERY_HIGH"}} {
				active, err := p.Strategy(record.Record.ID, overlays)
				if err != nil {
					t.Fatal(err)
				}
				assertSharedGovernorEquivalent(t, context.Background(), p, active)
			}
		})
	}
}

// Admitted scalar absence (including overlay-only presence) and first-error
// ordering are tested without unsafe mutation of immutable rules internals.
func sharedGovernorSyntheticProgram(t *testing.T, remove []string, extra, sequences string) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["UnitBuildLists.txt"] = []byte(`L { Unit U0 Unit U1 } EMPTY {}`)
	files["BuildingBuildLists.txt"] = []byte(`BUILDINGS { Building B0 Building B1 } EMPTY_BUILDINGS {}`)
	files["WonderBuildLists.txt"] = []byte(`WONDERS { Wonder W0 } EMPTY_WONDERS {}`)
	if sequences == "" {
		sequences = `S0 { BuildListElement { AllUnitBuildList GarrisonUnitBuildList BuildingBuildList BUILDINGS WonderBuildList WONDERS Freight Infrastructure Capitalization } BuildListElement { BuildingBuildList EMPTY_BUILDINGS WonderBuildList EMPTY_WONDERS } BuildListElement {} } S1 {}`
	}
	files["BuildListSequences.txt"] = []byte(sequences)
	base := `UnitSupportPercent 0.25 BuildTransportProductionLevel 0.4 BuildSettlerProductionLevel 0.6 AirUnitsPercent 0.1 SeaUnitsPercent 0.2 RangedUnitsPercent 0.3 OffensiveUnitsPercent 0.15 DefensiveUnitsPercent 0.25 SettlerUnitsCount -2 SpecialUnitsCount -2147483648 SeaTransportUnitsCount 2147483647 AirTransportUnitsCount -1 OffensiveGarrisonCount -3 DefensiveGarrisonCount 2 RangedGarrisonCount 3 AirUnitList L SeaUnitList L FreightUnitList EMPTY SpecialUnitList L SeaTransportUnitList L AirTransportUnitList L SettlerUnitList L RangedUnitList L OffensiveUnitList L DefensiveUnitList L`
	for _, item := range remove {
		base = strings.Replace(base, item, "", 1)
	}
	files["strategies.txt"] = []byte("BASE { " + base + " " + extra + " } OVERLAY { UnitSupportPercent 0.9 AirUnitsPercent 0.8 } ABSENT {}")
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Unit", IDs: []string{"U0", "U1"}}, {Kind: "Building", IDs: []string{"B0", "B1"}}, {Kind: "Wonder", IDs: []string{"W0"}}}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSharedGovernorPolicyWholeHEADSyntheticPresenceOrderAndFirstErrors(t *testing.T) {
	rulesText := `BuildListSequenceElement { Priority -2 BuildListSequence S0 Default } BuildListSequenceElement { Priority 8 BuildListSequence S1 ProductionCities GrowthCities CommerceCities HappyCities ThreatenedCities PowerCities Top 0 Bottom 0 } BuildListSequenceElement { Priority 8 BuildListSequence S0 ProductionCities Top 0.25 Bottom 0.1 }`
	for _, tc := range []struct {
		name                   string
		remove                 []string
		extra, sequences, want string
	}{
		{name: "compound-flags-ordered-ties-signed", extra: rulesText},
		{name: "no-choice"},
		{name: "default", extra: `BuildListSequenceElement { Priority 0 BuildListSequence S1 Default }`},
		{name: "empty-sequences", sequences: `S0 {} S1 {}`, extra: rulesText},
		{name: "support-before-list", remove: []string{"UnitSupportPercent 0.25", "AirUnitList L"}, want: "active governor strategy lacks UnitSupportPercent"},
		{name: "transport-before-list", remove: []string{"BuildTransportProductionLevel 0.4", "AirUnitList L"}, want: "active governor strategy lacks BuildTransportProductionLevel"},
		{name: "settler-before-list", remove: []string{"BuildSettlerProductionLevel 0.6", "AirUnitList L"}, want: "active governor strategy lacks BuildSettlerProductionLevel"},
		{name: "air-list-before-percent", remove: []string{"AirUnitList L", "AirUnitsPercent 0.1"}, want: "native governor list AirUnitList unavailable"},
		{name: "air-percent-before-sea", remove: []string{"AirUnitsPercent 0.1", "SeaUnitList L"}, want: "active governor strategy lacks AirUnitsPercent"},
		{name: "sea-list", remove: []string{"SeaUnitList L"}, want: "native governor list SeaUnitList unavailable"},
		{name: "defense-list", remove: []string{"DefensiveUnitList L"}, want: "native governor list DefensiveUnitList unavailable"},
		{name: "signed-count-absent", remove: []string{"SpecialUnitsCount -2147483648"}, want: "active governor strategy lacks SpecialUnitsCount"},
		{name: "garrison-absent", remove: []string{"RangedGarrisonCount 3"}, want: "active governor strategy lacks RangedGarrisonCount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := sharedGovernorSyntheticProgram(t, tc.remove, tc.extra, tc.sequences)
			for _, overlays := range [][]string{nil, {"OVERLAY"}} {
				active, err := p.Strategy("BASE", overlays)
				if err != nil {
					t.Fatal(err)
				}
				_, err = headGovernorCompileOriginalGovernorBuildPolicy(context.Background(), p, active)
				if governorErrorText(err) != tc.want {
					t.Fatalf("first-error contract=%v want %s", err, tc.want)
				}
				assertSharedGovernorEquivalent(t, context.Background(), p, active)
			}
		})
	}
}

func TestSharedGovernorPolicyWholeHEADNilForeignAndCanceledInputs(t *testing.T) {
	p := governorBuildProgram(t, false)
	active, _ := p.Strategy("BASE", nil)
	foreign := governorBuildProgram(t, false, true)
	other, _ := foreign.Strategy("BASE", nil)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		p    *rules.OriginalAIProgram
		s    *rules.OriginalAIEffectiveRecord
	}{
		{"nil-context", nil, p, active}, {"nil-program", context.Background(), nil, active}, {"nil-strategy", context.Background(), p, nil},
		{"canceled", canceled, p, active}, {"nil-before-cancel", canceled, nil, active}, {"foreign", context.Background(), p, other}, {"cancel-before-foreign", canceled, p, other},
	} {
		t.Run(tc.name, func(t *testing.T) { assertSharedGovernorEquivalent(t, tc.ctx, tc.p, tc.s) })
	}
	var shared *governorpolicy.OriginalGovernorBuildPolicy
	var old *headGovernorOriginalGovernorBuildPolicy
	var adapter *OriginalGovernorBuildPolicy
	governorEquivalentValue(t, "nil demand", shared.DemandPolicy(), old.DemandPolicy())
	governorEquivalentValue(t, "nil rules", shared.SequenceRules(), old.SequenceRules())
	if shared.CatalogHash() != "" || shared.Sequences() != nil {
		t.Fatal("nil shared accessor changed")
	}
	for _, selectFn := range []func(retail.CityRanks) (string, error){
		func(r retail.CityRanks) (string, error) { s, e := shared.SelectSequence(r); return s.ID, e },
		func(r retail.CityRanks) (string, error) { s, e := adapter.SelectSequence(r); return s.ID, e },
	} {
		_, err := selectFn(retail.CityRanks{})
		_, want := old.SelectSequence(retail.CityRanks{})
		if governorErrorText(err) != governorErrorText(want) {
			t.Fatal("nil selector error changed")
		}
	}
}

// Cancellation is observed at every original compiler check, and then at the
// adapter's EXISTING final check after copying. This is not a late-cancel fix.
type governorCancelObservationContext struct {
	context.Context
	cancel    context.CancelFunc
	calls, at int
}

func (c *governorCancelObservationContext) Err() error {
	c.calls++
	if c.calls == c.at {
		c.cancel()
	}
	return c.Context.Err()
}
func newGovernorCancelContext(at int) *governorCancelObservationContext {
	ctx, cancel := context.WithCancel(context.Background())
	return &governorCancelObservationContext{Context: ctx, cancel: cancel, at: at}
}
func TestSharedGovernorPolicyWholeHEADCancellationPositionsAndAdapterCopy(t *testing.T) {
	p := governorBuildProgram(t, false)
	active, _ := p.Strategy("BASE", nil)
	count := newGovernorCancelContext(0)
	defer count.cancel()
	if _, err := governorpolicy.CompileOriginalGovernorBuildPolicy(count, p, active); err != nil {
		t.Fatal(err)
	}
	for at := 1; at <= count.calls; at++ {
		oldCtx, sharedCtx, adapterCtx := newGovernorCancelContext(at), newGovernorCancelContext(at), newGovernorCancelContext(at)
		old, oe := headGovernorCompileOriginalGovernorBuildPolicy(oldCtx, p, active)
		shared, se := governorpolicy.CompileOriginalGovernorBuildPolicy(sharedCtx, p, active)
		adapter, ae := CompileOriginalGovernorBuildPolicy(adapterCtx, p, active)
		oldCtx.cancel()
		sharedCtx.cancel()
		adapterCtx.cancel()
		if old != nil || shared != nil || adapter != nil || oe != context.Canceled || se != oe || ae != oe {
			t.Fatalf("cancel observation %d changed: %v/%v/%v", at, oe, se, ae)
		}
	}
	late := newGovernorCancelContext(count.calls + 1)
	defer late.cancel()
	if got, err := CompileOriginalGovernorBuildPolicy(late, p, active); got != nil || err != context.Canceled || late.calls != count.calls+1 {
		t.Fatal("existing post-copy cancellation check lost", err)
	}
}

func TestSharedGovernorPolicyAccessorOwnership(t *testing.T) {
	p := sharedGovernorSyntheticProgram(t, nil, `BuildListSequenceElement { Priority 1 BuildListSequence S0 ProductionCities Top 0.25 Bottom 0.1 }`, "")
	active, _ := p.Strategy("BASE", nil)
	policy, err := governorpolicy.CompileOriginalGovernorBuildPolicy(context.Background(), p, active)
	if err != nil {
		t.Fatal(err)
	}
	// Preserve HEAD's admitted empty list in the shared snapshot and adapter's
	// PRIVATE data, while the legacy public accessor still returns nil for it.
	demandSnapshot := policy.DemandPolicy()
	if demandSnapshot.Roles[retail.RoleFreight].Units == nil || len(demandSnapshot.Roles[retail.RoleFreight].Units) != 0 {
		t.Fatal("shared snapshot collapsed an admitted nonnil empty list")
	}
	zeroPolicy := &governorpolicy.OriginalGovernorBuildPolicy{}
	if zeroPolicy.DemandPolicy().Roles[retail.RoleFreight].Units != nil {
		t.Fatal("shared snapshot fabricated an absent list")
	}
	adapter, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, active)
	if err != nil || adapter.demand.Roles[retail.RoleFreight].Units == nil || adapter.DemandPolicy().Roles[retail.RoleFreight].Units != nil {
		t.Fatal("private empty list or legacy public nil snapshot changed", err)
	}
	before := policy.Sequences()
	legacySequence, _ := policy.Sequence("S0")
	if before[0].Elements[1].Buildings.Items == nil || before[0].Elements[1].Wonders.Items == nil || adapter.sequences[0].Elements[1].Buildings.Items == nil || adapter.sequences[0].Elements[1].Wonders.Items == nil {
		t.Fatal("owned persistence snapshot collapsed admitted empty nested lists")
	}
	if legacySequence.Elements[1].Buildings.Items != nil || legacySequence.Elements[1].Wonders.Items != nil || governorpolicy.CloneSequence(before[0]).Elements[1].Buildings.Items != nil {
		t.Fatal("legacy single-sequence/clone empty-list semantics changed")
	}
	want, _ := json.Marshal(before)
	mutate := func(s *governorpolicy.OriginalGovernorBuildSequence) {
		s.ID = "changed"
		s.Elements[0].AllUnits = false
		s.Elements[0].Buildings.Items[0] = "changed"
		s.Elements[0].Wonders.Items[0] = "changed"
		s.Elements[1].Buildings.Items = append(s.Elements[1].Buildings.Items, "changed")
		s.Elements[1].Wonders = nil
	}
	first := policy.Sequences()
	mutate(&first[0])
	first[1].Elements = append(first[1].Elements, retail.BuildSequenceElement{Capitalization: true})
	sequence, _ := policy.Sequence("S0")
	mutate(&sequence)
	original := before[0]
	clone := governorpolicy.CloneSequence(original)
	mutate(&clone)
	got, _ := json.Marshal(policy.Sequences())
	originalBytes, _ := json.Marshal(before)
	if string(got) != string(want) || string(originalBytes) != string(want) {
		t.Fatal("nested accessor or CloneSequence aliases policy/input")
	}
	copyRules := policy.SequenceRules()
	*copyRules[0].Top = 99
	*copyRules[0].Bottom = 99
	copyRules[0].SequenceID = "changed"
	if r := policy.SequenceRules()[0]; *r.Top != .25 || *r.Bottom != .1 || r.SequenceID != "S0" {
		t.Fatal("rule pointer ownership lost")
	}
	demand := policy.DemandPolicy()
	demand.Roles[retail.RoleAir].Units[0] = "changed"
	if policy.DemandPolicy().Roles[retail.RoleAir].Units[0] != "U0" {
		t.Fatal("demand aliases policy")
	}
	// A caller-owned empty-but-present list must remain a nonnil list pointer.
	empty := governorpolicy.CloneSequence(governorpolicy.OriginalGovernorBuildSequence{Elements: []retail.BuildSequenceElement{{Buildings: &retail.GovernorBuildList{}, Wonders: &retail.GovernorBuildList{}}}})
	if empty.Elements[0].Buildings == nil || empty.Elements[0].Wonders == nil {
		t.Fatal("clone erased optional list presence")
	}
}
