// Package governorpolicy compiles immutable admitted source governor policy.
// It has no controller/engine dependency and supplies no gameplay authority.
package governorpolicy

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalGovernorBuildSequence struct {
	ID       string
	Ordinal  int
	Elements []retail.BuildSequenceElement
}

// OriginalGovernorBuildPolicy binds static policy only. Current native economic,
// own roster/queue/rank/build eligibility facts and ordinary commands stay outside
// this immutable program; unavailable facts are never invented by composition.
type OriginalGovernorBuildPolicy struct {
	hash                         string
	demand                       retail.GovernorDemandPolicy
	sequences                    []OriginalGovernorBuildSequence
	byID                         map[string]int
	sequenceRules                []retail.BuildSequenceRule
	transportLevel, settlerLevel float64
}

func (p *OriginalGovernorBuildPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func (p *OriginalGovernorBuildPolicy) DemandPolicy() retail.GovernorDemandPolicy {
	if p == nil {
		return retail.GovernorDemandPolicy{}
	}
	snapshot := p.demand
	for role := range snapshot.Roles {
		if p.demand.Roles[role].Units != nil {
			snapshot.Roles[role].Units = make([]string, len(p.demand.Roles[role].Units))
			copy(snapshot.Roles[role].Units, p.demand.Roles[role].Units)
		}
	}
	return snapshot
}
func (p *OriginalGovernorBuildPolicy) ProductionLevels() (float64, float64) {
	if p == nil {
		return 0, 0
	}
	return p.transportLevel, p.settlerLevel
}

// CloneSequence returns independent owned sequence data for adapter persistence.
func CloneSequence(sequence OriginalGovernorBuildSequence) OriginalGovernorBuildSequence {
	return cloneGovernorSequence(sequence)
}

func cloneGovernorSequence(sequence OriginalGovernorBuildSequence) OriginalGovernorBuildSequence {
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

// Sequences returns an owned snapshot for existing controller memory adapters.
func (p *OriginalGovernorBuildPolicy) Sequences() []OriginalGovernorBuildSequence {
	if p == nil {
		return nil
	}
	out := make([]OriginalGovernorBuildSequence, 0, len(p.sequences))
	for _, sequence := range p.sequences {
		snapshot := sequence
		// Persistence needs the exact admitted representation. The legacy
		// single-sequence accessor intentionally retains its old clone semantics.
		if sequence.Elements != nil {
			snapshot.Elements = make([]retail.BuildSequenceElement, len(sequence.Elements))
			copy(snapshot.Elements, sequence.Elements)
		}
		for i, element := range sequence.Elements {
			for _, list := range []struct {
				source *retail.GovernorBuildList
				target **retail.GovernorBuildList
			}{{element.Buildings, &snapshot.Elements[i].Buildings}, {element.Wonders, &snapshot.Elements[i].Wonders}} {
				if list.source != nil {
					*list.target = &retail.GovernorBuildList{}
					if list.source.Items != nil {
						(*list.target).Items = make([]string, len(list.source.Items))
						copy((*list.target).Items, list.source.Items)
					}
				}
			}
		}
		out = append(out, snapshot)
	}
	return out
}

func (p *OriginalGovernorBuildPolicy) Sequence(id string) (OriginalGovernorBuildSequence, bool) {
	if p == nil {
		return OriginalGovernorBuildSequence{}, false
	}
	index, known := p.byID[strings.ToLower(id)]
	if !known {
		return OriginalGovernorBuildSequence{}, false
	}
	return cloneGovernorSequence(p.sequences[index]), true
}
func (p *OriginalGovernorBuildPolicy) SequenceRules() []retail.BuildSequenceRule {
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
func (p *OriginalGovernorBuildPolicy) SelectSequence(ranks retail.CityRanks) (OriginalGovernorBuildSequence, error) {
	if p == nil || len(p.sequences) == 0 {
		return OriginalGovernorBuildSequence{}, fmt.Errorf("native governor sequences unavailable")
	}
	id, err := retail.SelectBuildSequence(p.sequenceRules, ranks)
	if err != nil {
		return OriginalGovernorBuildSequence{}, err
	}
	if id == "" {
		// AI-012: no sequence rule is no choice, not DB[-1]/arbitrary record0.
		return OriginalGovernorBuildSequence{}, nil
	}
	sequence, known := p.Sequence(id)
	if !known {
		return OriginalGovernorBuildSequence{}, fmt.Errorf("native governor sequence reference unavailable")
	}
	return sequence, nil
}

type OriginalGovernorBuildDecision struct {
	CatalogHash, SequenceID string
	SequenceOrdinal         int
	Choice                  retail.ProductionChoice
}

// ChooseCityBuild closes static composition into the native selector without
// permitting a caller's ad-hoc element list/thresholds/policy to override pins.
// Demand, ranks, economy and legality remain explicitly produced observations.
func (p *OriginalGovernorBuildPolicy) ChooseCityBuild(input retail.CityBuildInput, ranks retail.CityRanks) (OriginalGovernorBuildDecision, error) {
	sequence, err := p.SelectSequence(ranks)
	if err != nil {
		return OriginalGovernorBuildDecision{}, err
	}
	result := OriginalGovernorBuildDecision{CatalogHash: p.hash, SequenceID: sequence.ID, SequenceOrdinal: sequence.Ordinal, Choice: retail.ProductionChoice{Role: retail.UnitRoleCount}}
	if sequence.ID == "" {
		return result, nil
	}
	input.Inventory.Policy = p.DemandPolicy()
	input.Elements = sequence.Elements
	input.City.TransportProductionLevel = p.transportLevel
	input.City.SettlerProductionLevel = p.settlerLevel
	result.Choice, err = retail.ChooseNextBuild(input)
	if err != nil {
		return OriginalGovernorBuildDecision{}, err
	}
	return result, nil
}
func governorFieldPresent(field rules.RetailRawField, key string) bool {
	for _, child := range field.Fields {
		if strings.EqualFold(child.Key, key) {
			return true
		}
	}
	return false
}
func governorPolicyFloat(raw, key string) (float64, error) {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("missing/invalid native governor %s", key)
	}
	return value, nil
}
func governorPolicyCount(raw, key string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("missing/invalid native governor %s", key)
	}
	return value, nil
}
func CompileOriginalGovernorBuildPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (result *OriginalGovernorBuildPolicy, err error) {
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
	policy := &OriginalGovernorBuildPolicy{hash: program.ContentHash(), byID: make(map[string]int)}
	scalarFloat := func(key string) (float64, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return 0, fmt.Errorf("active governor strategy lacks %s", key)
		}
		return governorPolicyFloat(raw, key)
	}
	scalarCount := func(key string) (int64, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return 0, fmt.Errorf("active governor strategy lacks %s", key)
		}
		return governorPolicyCount(raw, key)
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
		sequence := OriginalGovernorBuildSequence{ID: source.Record.ID, Ordinal: source.Ordinal}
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
				if !governorFieldPresent(field, reference.key) {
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
			if governorFieldPresent(source, bound.key) {
				value, err := governorPolicyFloat(source.FirstValue(bound.key), bound.key)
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
