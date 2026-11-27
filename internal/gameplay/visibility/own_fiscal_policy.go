package visibility

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OwnFiscalPolicy is the detached observation for a fiscal callback before it
// needs ordinary action advice. It contains no action list or map facts.
type OwnFiscalPolicy struct {
	Identity              *engine.NativePlayerIdentity
	Cursor                *engine.NativeParticipantCursor
	DiplomaticParticipant *engine.NativeDiplomaticParticipant
	Rates                 *engine.OwnFiscalRatesProjection
	Reference             *engine.NativeSourceCallbackReference
	Rules                 engine.ControllerRulesView
	ProjectedRulesHash    string
}

// ReadOwnFiscalPolicy is only for a synchronous, non-borrowed factory read.
// Unsupported profiles and failed reads return to full projection for its error order.
func ReadOwnFiscalPolicy(state engine.State, actor string) (OwnFiscalPolicy, bool) {
	if actor == "" {
		return OwnFiscalPolicy{}, false
	}
	ctx := context.Background()
	var frontier engine.ControllerFrontierRead
	inspector, _, visible, rows, err := prepareViewerInspection(ctx, &state, actor, true, &frontier)
	if err != nil || frontier.ReferenceError != nil || !inspector.UsesNativeCellConnectivity() {
		return OwnFiscalPolicy{}, false
	}
	// Even non-policy spatial errors must go through the full reader. Check only
	// today's visible cells, never remembered cells in this viewer's fog.
	version, err := rules.DefinitionsVersion(state.Rules.Definitions)
	if err != nil || version != rules.CTP2CompatibilityVersion || !inspector.CurrentPlanningCellsAvailable(actor, visible, rows) {
		return OwnFiscalPolicy{}, false
	}
	var owner Projection
	if err = readViewerOwnerHeaders(ctx, state, actor, inspector, true, &owner); err != nil {
		return OwnFiscalPolicy{}, false
	}
	for _, city := range state.Cities {
		if city.OwnerID == actor && visible[city.TileID] {
			if err := readNativeCitySaleOptions(ctx, nil, inspector, actor, city.ID, state.Rules.ContentHash, state.Revision, state.Phase.Turn); err != nil {
				return OwnFiscalPolicy{}, false
			}
		}
	}
	r, err := inspector.ControllerRules()
	if err != nil {
		return OwnFiscalPolicy{}, false
	}
	return OwnFiscalPolicy{
		Cursor: owner.OwnNativeParticipant, Identity: owner.OwnNativeIdentity,
		DiplomaticParticipant: owner.OwnNativeDiplomaticParticipant, Rates: inspector.OwnFiscalRates(actor),
		Rules: r, Reference: frontier.Reference, ProjectedRulesHash: state.Rules.ContentHash,
	}, true
}
