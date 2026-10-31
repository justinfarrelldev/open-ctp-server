package service

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Always override caller configuration. Engine invokes this factory only AFTER
// its actual original work CAS/evidence admission and BEFORE any body/ID/RNG.
// The projection/program/work all come from this SAME locked old aggregate;
// there is no second read, speculative Apply or controller canonical-state input.
func nativeParticipantSources(ctx context.Context, state engine.State, sources engine.Sources) engine.Sources {
	sources.PrepareNativeParticipantProgress = func(request engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
		if ctx == nil {
			return nil, fmt.Errorf("native source gateway requires context")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if state.AIControl == nil || request.GameID != state.AIControl.GameID || request.Revision != state.Revision || request.Sequence != state.EventSequence || request.Turn != state.Phase.Turn {
			return nil, fmt.Errorf("native source gateway lost locked old frontier")
		}
		runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return nil, err
		}
		if runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion {
			return nil, fmt.Errorf("native source gateway actual profile unavailable")
		}
		program, err := runtime.NativeController.Program()
		if err != nil {
			return nil, err
		}
		projection, err := visibility.ProjectContext(ctx, state, request.Command.ActorPlayerID)
		if err != nil {
			return nil, err
		}
		input := ai.ControllerInput{Projection: projection, GameID: state.AIControl.GameID, EventSequence: state.EventSequence, Version: state.AIControl.Version, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash}
		for _, work := range state.AIControl.Players {
			if work.PlayerID == request.Command.ActorPlayerID {
				copy := work
				copy.Data = append([]byte(nil), work.Data...)
				input.Work = &copy
				break
			}
		}
		return ai.NewNativeParticipantProgressFactory(ctx, input, program)(request)
	}
	return sources
}
