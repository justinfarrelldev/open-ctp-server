package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// MapAnalysis::Update sums ArmyData::CountNuclearUnits, which includes each
// direct member and its DIRECT cargo (ArmyData.cpp8581). Only the complete own
// physical observation is used, never foreign intelligence or a visible-unit
// census. Missing source data is unknown; contradictory data is an error.
func sourceOwnerNuclearCount(ctx context.Context, in ControllerInput) (*int64, error) {
	if ctx == nil {
		return nil, fmt.Errorf("source arsenal reader requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := in.Projection.NativePhysicalOrder
	actor := in.Projection.ViewerPlayerID
	if p == nil || p.Version != rules.NativePhysicalOrderVersion || p.PlayerID != actor || p.UnitIDs == nil || p.Armies == nil || p.Cargo == nil {
		return nil, nil
	}
	units := map[string]visibility.UnitProjection{}
	for _, u := range in.Projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if u.OwnerID != actor {
			continue
		}
		if u.ID == "" {
			return nil, fmt.Errorf("owned arsenal unit identity missing")
		}
		if _, exists := units[u.ID]; exists {
			return nil, fmt.Errorf("duplicate owned arsenal unit")
		}
		units[u.ID] = u
	}
	owned := map[string]bool{}
	for _, id := range p.UnitIDs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if id == "" || owned[id] {
			return nil, fmt.Errorf("invalid source arsenal unit roster")
		}
		if _, exists := units[id]; !exists {
			return nil, nil
		}
		owned[id] = true
	}
	if len(units) != len(owned) {
		return nil, fmt.Errorf("source arsenal roster disagrees with owned projection")
	}
	definitions := map[string]rules.RuntimeUnitDefinition{}
	var catalog []rules.RuntimeUnitDefinition
	if in.Projection.Rules != nil {
		catalog = in.Projection.Rules.Units
	}
	for _, d := range catalog {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := strings.ToLower(d.ID)
		if _, exists := definitions[id]; exists {
			return nil, fmt.Errorf("duplicate source arsenal unit definition")
		}
		definitions[id] = d
	}
	cargo := map[string][]string{}
	passengers := map[string]bool{}
	for _, row := range p.Cargo {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !owned[row.TransportUnitID] || row.UnitIDs == nil {
			return nil, fmt.Errorf("invalid source arsenal carrier")
		}
		if _, exists := cargo[row.TransportUnitID]; exists {
			return nil, fmt.Errorf("duplicate source arsenal cargo row")
		}
		cargo[row.TransportUnitID] = row.UnitIDs
		for _, id := range row.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !owned[id] || id == row.TransportUnitID || passengers[id] || units[id].TransportID != row.TransportUnitID {
				return nil, fmt.Errorf("invalid source arsenal cargo membership")
			}
			passengers[id] = true
		}
	}
	for id, u := range units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if u.TransportID != "" && !passengers[id] {
			return nil, fmt.Errorf("source arsenal cargo roster incomplete")
		}
	}
	var count int64
	counted := map[string]bool{}
	armies := map[string]bool{}
	add := func(id string) (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if counted[id] {
			return false, fmt.Errorf("source arsenal member counted twice")
		}
		counted[id] = true
		definition, exists := definitions[strings.ToLower(units[id].TypeID)]
		if !exists || definition.OriginalClass == nil || definition.OriginalClass.Version != rules.OriginalUnitClassVersion {
			return false, nil
		}
		// Checked wide accumulation: do not copy MapAnalysis's signed16 total wrap.
		// Each distinct actual owned member contributes at most1, so the complete
		// bounded physical observation itself bounds this signed64 sum.
		if definition.OriginalClass.Nuclear {
			count++
		}
		return true, nil
	}
	for _, army := range p.Armies {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if army.ArmyID == "" || armies[army.ArmyID] || army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(army.UnitIDs) == 0 {
			return nil, fmt.Errorf("invalid source arsenal army")
		}
		armies[army.ArmyID] = true
		for _, id := range army.UnitIDs {
			if !owned[id] || units[id].ArmyID != army.ArmyID || units[id].TransportID != "" {
				return nil, fmt.Errorf("source arsenal army membership mismatch")
			}
			known, err := add(id)
			if err != nil || !known {
				return nil, err
			}
			for _, passenger := range cargo[id] {
				known, err = add(passenger)
				if err != nil || !known {
					return nil, err
				}
			}
		}
	}
	for id, u := range units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if u.ArmyID != "" && !counted[id] {
			return nil, fmt.Errorf("source arsenal army roster incomplete")
		}
	}
	return &count, nil
}
