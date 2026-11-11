package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// Classic AI's historical ordinary proposal ID is replay data. The AI must
// still consume the actual legal action; preserve its old ID at the producer,
// not by letting it replace the advertised payload or invent permission.
func legacyUnionProposalPrefix(state engine.State, projection Projection, actor string) string {
	if projection.Rules != nil && (projection.Rules.DiplomaticCommandsVersion != "" || projection.Rules.Movement != nil && projection.Rules.Movement.RetailMovementVersion != 0) {
		return "client-union-"
	}
	for _, player := range state.Players {
		if player.ID == actor && player.Controller == engine.ControllerAI {
			return "ai-union-"
		}
	}
	return "client-union-"
}
