package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// GovernorProductionReplacement computes only one owned city's replacement
// catalog from the SAME revision as the supplied controller frame. It performs
// no command, work update, identity allocation or canonical world projection.
func (g *AIGateway) GovernorProductionReplacement(ctx context.Context, gameID int64, playerID, cityID string, revision int64) (ai.GovernorReplacementQuote, error) {
	if ctx == nil {
		return ai.GovernorReplacementQuote{}, commandError(400, "replacement query requires context")
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.GovernorReplacementQuote{}, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.GovernorReplacementQuote{}, commandError(403, "replacement query requires its active server actor")
	}
	if state.Terminal.Ended {
		return ai.GovernorReplacementQuote{}, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion || state.AIControl.RulesHash != state.Rules.ContentHash {
		return ai.GovernorReplacementQuote{}, commandError(422, "replacement query requires supported pinned controller")
	}
	if revision != state.Revision {
		return ai.GovernorReplacementQuote{}, commandError(409, "replacement query snapshot is stale")
	}
	if !visibility.ProductionEditsAuthorized(state, playerID) {
		return ai.GovernorReplacementQuote{}, commandError(422, "replacement query is unavailable in this phase")
	}
	options, err := engine.InspectProductionReplacement(state, cityID, playerID, true)
	if err != nil {
		return ai.GovernorReplacementQuote{}, err
	}
	if options == nil {
		return ai.GovernorReplacementQuote{}, commandError(403, "replacement city is not owned")
	}
	if err := ctx.Err(); err != nil {
		return ai.GovernorReplacementQuote{}, err
	}
	return ai.GovernorReplacementQuote{Identity: ai.ControllerIdentity{GameID: gameID, PlayerID: playerID, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash}, Revision: state.Revision, Turn: state.Phase.Turn, CityID: cityID, Options: options}, nil
}

var _ ai.GovernorReplacementSource = (*AIGateway)(nil)
