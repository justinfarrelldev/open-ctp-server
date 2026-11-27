package service

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Always override caller configuration. The engine invokes this factory only
// after original work CAS/evidence admission. Pure source progress may change
// the current callback, but not the original locked identity, frontier or work.
// Projection uses that actual engine snapshot without another store read.
func nativeParticipantSources(ctx context.Context, state engine.State, sources engine.Sources) engine.Sources {
	return projectedNativePolicy(ctx, state).Sources(sources)
}

func projectedNativePolicy(ctx context.Context, state engine.State) engine.ProjectedNativePolicy {
	return func(actual engine.State, request engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if ctx == nil {
			return nil, fmt.Errorf("native source gateway requires context")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if state.AIControl == nil || actual.AIControl == nil || request.GameID != state.AIControl.GameID || actual.AIControl.GameID != state.AIControl.GameID || actual.Rules.ContentHash != state.Rules.ContentHash || actual.AIControl.RulesHash != state.AIControl.RulesHash || actual.AIControl.CatalogHash != state.AIControl.CatalogHash || actual.AIControl.Version != state.AIControl.Version || request.RulesHash != state.Rules.ContentHash || request.CatalogHash != state.AIControl.CatalogHash || request.Revision != state.Revision || actual.Revision != state.Revision || request.Sequence != state.EventSequence || actual.EventSequence != state.EventSequence || request.Turn != state.Phase.Turn || actual.Phase.Turn != state.Phase.Turn {
			return nil, fmt.Errorf("native source gateway lost original locked identity/pins/frontier")
		}
		actor := request.Cursor.PlayerID
		if request.Command.ActorPlayerID != "" && request.Command.ActorPlayerID != actor {
			return nil, fmt.Errorf("native source request actor mismatch")
		}
		workFor := func(s engine.State) *engine.AIPlayerWork {
			for _, work := range s.AIControl.Players {
				if work.PlayerID == actor {
					return &work
				}
			}
			return nil
		}
		actualWork, originalWork := workFor(actual), workFor(state)
		if !reflect.DeepEqual(actualWork, originalWork) || !reflect.DeepEqual(request.OldWork, originalWork) {
			return nil, fmt.Errorf("native source gateway changed the original work CAS root")
		}
		if settledNativeFiscalPolicy(ctx, actual, actualWork, request) {
			return engine.NewNativePolicyDecision(request, engine.NativeParticipantPolicyKnownNone, nil)
		}
		if input, ok := countryHeaderFactoryInput(ctx, actual, request); ok {
			return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
		}
		if input, ok := countryChooserFactoryInput(ctx, actual, request); ok {
			return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
		}
		if input, ok := sliderFactoryInput(ctx, actual, request); ok {
			return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
		}
		if input, ok := matchingTaskFactoryInput(ctx, actual, request); ok {
			return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
		}
		input, err := nativeSourceInputFromSnapshot(ctx, actual, state.AIControl.GameID, actor, request.SourceCallback)
		if err != nil {
			return nil, err
		}
		if input.NativeProfile != rules.NativeParticipantLifecycleVersion || input.NativeProgram == nil {
			return nil, fmt.Errorf("native source gateway actual profile unavailable")
		}
		return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
	}
}
