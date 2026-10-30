package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// SettlementSites is an actor-bound requested-cell observation query, never a
// canonical hidden-site oracle or prospective unit/order/movement permission.
func (g *AIGateway) SettlementSites(ctx context.Context, gameID int64, playerID string, revision int64, tileIDs []string) (ai.SettlementSiteBatch, error) {
	if ctx == nil || len(tileIDs) > 4096 {
		return ai.SettlementSiteBatch{}, commandError(400, "invalid settlement site query")
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.SettlementSiteBatch{}, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.SettlementSiteBatch{}, commandError(403, "settlement query requires active own server actor")
	}
	if state.Terminal.Ended {
		return ai.SettlementSiteBatch{}, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion || state.AIControl.RulesHash != state.Rules.ContentHash {
		return ai.SettlementSiteBatch{}, commandError(422, "settlement query requires supported pinned controller")
	}
	if revision != state.Revision {
		return ai.SettlementSiteBatch{}, commandError(409, "settlement site query is stale")
	}
	projection, err := visibility.Project(state, playerID)
	if err != nil {
		return ai.SettlementSiteBatch{}, err
	}
	sites, err := visibility.QuoteSettlementSites(ctx, projection, tileIDs)
	if err != nil {
		return ai.SettlementSiteBatch{}, err
	}
	return ai.SettlementSiteBatch{Identity: ai.ControllerIdentity{GameID: gameID, PlayerID: playerID, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash}, Revision: revision, Turn: state.Phase.Turn, Sites: sites}, nil
}

var _ ai.SettlementSiteSource = (*AIGateway)(nil)
