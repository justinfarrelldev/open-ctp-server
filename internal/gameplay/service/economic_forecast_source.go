package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type ownEconomicForecastReader interface {
	OwnEconomicForecast(context.Context, engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error)
}

// preparedEconomicForecastSource stays INSIDE the canonical authority adapter.
// The controller receives only its quote interface, never Inspector/State. All
// probes share one authenticated immutable revision; submission still requires
// ordinary current revision/work CAS, so a stale quote grants no permission.
type preparedEconomicForecastSource struct {
	identity ai.ControllerIdentity
	revision int64
	turn     int
	reader   ownEconomicForecastReader
}

func (g *AIGateway) PrepareEconomicForecastSource(ctx context.Context, identity ai.ControllerIdentity, revision int64, turn int) (ai.EconomicForecastSource, error) {
	if ctx == nil {
		return nil, commandError(400, "economic preparation requires context")
	}
	state, err := g.readAIState(ctx, identity.GameID, identity.PlayerID)
	if err != nil {
		return nil, err
	}
	actor, known := statePlayer(state, identity.PlayerID)
	if !known || actor.Controller != engine.ControllerAI || actor.Lifecycle != engine.PlayerActive {
		return nil, commandError(403, "economic preparation requires its active server actor")
	}
	if state.Terminal.Ended {
		return nil, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion || state.AIControl.RulesHash != state.Rules.ContentHash {
		return nil, commandError(422, "economic preparation requires supported controller pins")
	}
	expected := ai.ControllerIdentity{GameID: state.AIControl.GameID, PlayerID: actor.ID, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash}
	if identity != expected || revision != state.Revision || turn != state.Phase.Turn {
		return nil, commandError(409, "economic preparation snapshot identity is stale")
	}
	inspector, err := engine.NewInspectorContext(ctx, state)
	if err != nil {
		return nil, err
	}
	return &preparedEconomicForecastSource{identity: expected, revision: revision, turn: turn, reader: inspector}, nil
}

func (s *preparedEconomicForecastSource) EconomicForecast(ctx context.Context, identity ai.ControllerIdentity, request engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error) {
	if ctx == nil {
		return nil, commandError(400, "economic query requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.reader == nil || identity != s.identity {
		return nil, commandError(403, "economic source identity mismatch")
	}
	if request.PlayerID != identity.PlayerID || request.RulesHash != identity.RulesHash || request.Revision != s.revision || request.Turn != s.turn {
		return nil, commandError(409, "economic request does not bind prepared snapshot")
	}
	// Six closed shared specialist roles, including reserved slaves. The
	// canonical producer validates every role/count; bound the adapter too.
	if len(request.Specialists) > 6 {
		return nil, commandError(422, "economic assignment exceeds supported bound")
	}
	return s.reader.OwnEconomicForecast(ctx, request)
}

var _ ai.EconomicForecastSourceFactory = (*AIGateway)(nil)
var _ ai.EconomicForecastSource = (*preparedEconomicForecastSource)(nil)
