package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OwnedPublicWorksDecision struct {
	Known    bool
	Plan     retail.PublicWorksPlan
	Commands []Candidate
}
type publicWorksKey struct{ tile, improvement string }

// PlanOwnedPublicWorks binds native utilities to actual current shared prices,
// owner materials/reserve and exact advertised unitless ordinary actions. This
// is a readonly snapshot plan, not retained execution/acceptance or resource
// authority. Reobserve/reconcile after commands; never treat issuance as success.
func PlanOwnedPublicWorks(ctx context.Context, input ControllerInput, policy *OriginalPublicWorksPolicy, goals []retail.UncostedPublicWorksGoal) (OwnedPublicWorksDecision, error) {
	var zero OwnedPublicWorksDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash {
		return zero, fmt.Errorf("foreign/unbound original public works policy")
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil {
		return zero, nil
	}
	if p.Diplomacy.PublicWorks < 0 || len(goals) > retail.MaxPublicWorksCandidates || len(p.Rules.TerrainImprovements) > retail.MaxPublicWorksCandidates {
		return zero, fmt.Errorf("invalid owned public works resources/queue")
	}
	definitions := make(map[string]rules.RuntimeTerrainImprovementDefinition, len(p.Rules.TerrainImprovements))
	for _, definition := range p.Rules.TerrainImprovements {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if !ownObservationID(definition.ID) {
			return zero, fmt.Errorf("invalid pinned improvement identity")
		}
		if _, duplicate := definitions[definition.ID]; duplicate {
			return zero, fmt.Errorf("duplicate pinned improvement identity")
		}
		definitions[definition.ID] = definition
	}
	// Resolve terrain-dependent prices only from current observed cells and the
	// same pinned public terrain records used by the ordinary engine/UI.
	terraformTiles := make(map[string]bool)
	for _, goal := range goals {
		if definition, known := definitions[goal.ImprovementID]; known && definition.TargetTerrain != "" {
			terraformTiles[goal.TileID] = true
		}
	}
	terrains := make(map[string]string, len(terraformTiles))
	if len(terraformTiles) > 0 {
		if p.Rules.Movement == nil {
			return zero, nil
		}
		for _, tile := range p.Tiles {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			if !terraformTiles[tile.ID] {
				continue
			}
			if _, duplicate := terrains[tile.ID]; duplicate {
				return zero, fmt.Errorf("duplicate observed terraform cell")
			}
			if tile.Stale || tile.Observed != p.Turn || !ownObservationID(tile.Terrain) {
				return zero, nil
			}
			terrains[tile.ID] = tile.Terrain
		}
	}
	costed := make([]retail.PublicWorksGoal, 0, len(goals))
	for _, goal := range goals {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		definition, known := definitions[goal.ImprovementID]
		if !known {
			return zero, nil
		}
		if definition.TargetTerrain != "" {
			terrain, known := terrains[goal.TileID]
			if !known {
				return zero, nil
			}
			var err error
			definition, err = rules.ResolveTerrainImprovement(definition, *p.Rules.Movement, terrain)
			if err != nil {
				return zero, err
			}
		}
		if definition.PublicWorksCost < 1 || definition.BuildTurns < 1 {
			return zero, nil
		}
		costed = append(costed, retail.PublicWorksGoal{TileID: goal.TileID, ImprovementID: definition.ID, Utility: goal.Utility, Cost: int64(definition.PublicWorksCost)})
	}
	plan, err := policy.Select(ctx, int64(p.Diplomacy.PublicWorks), costed)
	if err != nil {
		return zero, err
	}
	if len(plan.Goals) == 0 {
		return OwnedPublicWorksDecision{Known: true, Plan: plan, Commands: []Candidate{}}, nil
	}
	desired := make(map[publicWorksKey]bool, len(plan.Goals))
	tiles := make(map[string]bool, len(plan.Goals))
	for _, goal := range plan.Goals {
		desired[publicWorksKey{goal.TileID, goal.ImprovementID}] = true
		tiles[goal.TileID] = false
	}
	// Store only selected cells. Never construct an additional whole-map index.
	for _, tile := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if _, needed := tiles[tile.ID]; needed {
			if tiles[tile.ID] {
				return zero, fmt.Errorf("duplicate observed public works cell")
			}
			if tile.Stale || tile.Observed != p.Turn {
				return zero, nil
			}
			tiles[tile.ID] = true
		}
	}
	for _, known := range tiles {
		if !known {
			return zero, nil
		}
	}
	ownCities := make(map[string]bool)
	for _, city := range p.Cities {
		if city.OwnerID == p.ViewerPlayerID && !city.Stale && city.Observed == p.Turn {
			ownCities[city.ID] = true
		}
	}
	commands := make(map[publicWorksKey]Candidate, len(desired))
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != engine.CommandBuildImprovement {
			continue
		}
		var body engine.BuildImprovementPayload
		decoder := json.NewDecoder(bytes.NewReader(action.Payload))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			return zero, fmt.Errorf("invalid ordinary public works action body")
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			return zero, fmt.Errorf("trailing ordinary public works action body")
		}
		key := publicWorksKey{body.TileID, body.ImprovementID}
		if !desired[key] || body.UnitID != "" {
			continue
		}
		if action.TargetID != body.TileID || !ownCities[action.EntityID] {
			return zero, fmt.Errorf("ordinary public works action lost owner/target binding")
		}
		if _, present := commands[key]; !present {
			commands[key] = Candidate{Type: engine.CommandBuildImprovement, EntityID: action.EntityID, TargetID: body.TileID, Payload: append(json.RawMessage(nil), action.Payload...)}
		}
	}
	result := OwnedPublicWorksDecision{Known: true, Plan: plan, Commands: []Candidate{}}
	for _, goal := range plan.Goals {
		command, known := commands[publicWorksKey{goal.TileID, goal.ImprovementID}]
		if !known {
			return zero, nil
		}
		command.Payload = append(json.RawMessage(nil), command.Payload...)
		result.Commands = append(result.Commands, command)
	}
	return result, ctx.Err()
}
