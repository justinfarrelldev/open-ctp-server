package visibility

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Success certifies the spatial and sale-option reads omitted by an owner policy.
// On any failure the ordinary projector decides the original first error.
type ownPolicyInspection struct {
	owner     Projection
	inspector *engine.Inspector
	rules     engine.ControllerRulesView
	frontier  engine.ControllerFrontierRead
	memory    map[string]int
	visible   map[string]bool
	rows      []int
}

func prepareOwnPolicyInspection(state engine.State, actor string) (*ownPolicyInspection, bool) {
	if actor == "" {
		return nil, false
	}
	ctx := context.Background()
	var frontier engine.ControllerFrontierRead
	inspector, err := prepareViewerInspector(ctx, &state, actor, true, &frontier)
	if err != nil {
		return nil, false
	}
	memory, visible, rows, err := prepareViewerTiles(ctx, state, actor, inspector)
	if err != nil || frontier.ReferenceError != nil || !inspector.UsesNativeCellConnectivity() {
		return nil, false
	}
	// Even non-policy spatial errors must go through the full reader. Check only
	// today's visible cells, never remembered cells in this viewer's fog.
	version, err := rules.DefinitionsVersion(state.Rules.Definitions)
	if err != nil || version != rules.CTP2CompatibilityVersion || !inspector.CurrentPlanningCellsAvailable(actor, visible, rows) {
		return nil, false
	}
	var owner Projection
	if err = readViewerOwnerHeaders(ctx, state, actor, inspector, true, &owner); err != nil {
		return nil, false
	}
	for _, city := range state.Cities {
		if city.OwnerID == actor && visible[city.TileID] {
			if err := readNativeCitySaleOptions(ctx, nil, inspector, actor, city.ID, state.Rules.ContentHash, state.Revision, state.Phase.Turn); err != nil {
				return nil, false
			}
		}
	}
	r, err := inspector.ControllerRules()
	if err != nil {
		return nil, false
	}
	return &ownPolicyInspection{owner: owner, inspector: inspector, rules: r, frontier: frontier, memory: memory, visible: visible, rows: rows}, true
}
