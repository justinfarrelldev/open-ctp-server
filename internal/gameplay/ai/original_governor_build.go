package ai

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalGovernorBuildSequence = governorpolicy.OriginalGovernorBuildSequence

// This adapter preserves the existing private controller-memory representation.
// Static source compilation is shared with ordinary native gameplay; this copy
// is neither an independent rule source nor an execution permission.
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
	copy := p.demand
	for role := range copy.Roles {
		copy.Roles[role].Units = append([]string(nil), copy.Roles[role].Units...)
	}
	return copy
}
func (p *OriginalGovernorBuildPolicy) ProductionLevels() (float64, float64) {
	if p == nil {
		return 0, 0
	}
	return p.transportLevel, p.settlerLevel
}
func cloneGovernorSequence(sequence OriginalGovernorBuildSequence) OriginalGovernorBuildSequence {
	return governorpolicy.CloneSequence(sequence)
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

// Existing public-works policy shares these numeric parsing contracts.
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

func CompileOriginalGovernorBuildPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (*OriginalGovernorBuildPolicy, error) {
	compiled, err := governorpolicy.CompileOriginalGovernorBuildPolicy(ctx, program, strategy)
	if err != nil {
		return nil, err
	}
	transport, settler := compiled.ProductionLevels()
	sequences := compiled.Sequences()
	policy := &OriginalGovernorBuildPolicy{hash: compiled.CatalogHash(), demand: compiled.DemandPolicy(), sequences: sequences, sequenceRules: compiled.SequenceRules(), transportLevel: transport, settlerLevel: settler, byID: make(map[string]int, len(sequences))}
	for i, s := range sequences {
		policy.byID[strings.ToLower(s.ID)] = i
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return policy, nil
}
