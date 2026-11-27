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
		if err := nativePolicyContext(ctx); err != nil {
			return nil, err
		}
		var input ai.ControllerInput
		actor := request.Cursor.PlayerID
		readControllerWork(&input, state, actor)
		binding := engine.LockedNativePolicyBinding{Actor: actor, Version: input.Version, RulesHash: state.Rules.ContentHash, CatalogHash: input.CatalogHash, OldWork: input.Work, Revision: state.Revision, Sequence: state.EventSequence, Turn: state.Phase.Turn}
		if state.AIControl != nil {
			binding.GameID, binding.ControllerRulesHash = state.AIControl.GameID, state.AIControl.RulesHash
		}
		return projectNativePolicyAtBinding(ctx, binding, actual, request)
	}
}

func nativePolicyContext(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("native source gateway requires context")
	}
	return ctx.Err()
}

func projectedNativePolicyForBinding(ctx context.Context, original engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
	return func(actual engine.State, request engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if err := nativePolicyContext(ctx); err != nil {
			return nil, err
		}
		return projectNativePolicyAtBinding(ctx, original, actual, request)
	}
}

func projectNativePolicyAtBinding(ctx context.Context, original engine.LockedNativePolicyBinding, actual engine.State, request engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
	actor := request.Cursor.PlayerID
	if actual.AIControl == nil || original.GameID == 0 || original.Actor != actor || request.GameID != original.GameID || actual.AIControl.GameID != original.GameID || actual.Rules.ContentHash != original.RulesHash || actual.AIControl.RulesHash != original.ControllerRulesHash || actual.AIControl.CatalogHash != original.CatalogHash || actual.AIControl.Version != original.Version || request.RulesHash != original.RulesHash || request.CatalogHash != original.CatalogHash || request.Revision != original.Revision || actual.Revision != original.Revision || request.Sequence != original.Sequence || actual.EventSequence != original.Sequence || request.Turn != original.Turn || actual.Phase.Turn != original.Turn {
		return nil, fmt.Errorf("native source gateway lost original locked identity/pins/frontier")
	}
	if request.Command.ActorPlayerID != "" && request.Command.ActorPlayerID != actor {
		return nil, fmt.Errorf("native source request actor mismatch")
	}
	var actualWork *engine.AIPlayerWork
	for _, work := range actual.AIControl.Players {
		if work.PlayerID == actor {
			actualWork = &work
			break
		}
	}
	if !reflect.DeepEqual(actualWork, original.OldWork) || !reflect.DeepEqual(request.OldWork, original.OldWork) {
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
	input, err := nativeSourceInputFromSnapshot(ctx, actual, original.GameID, actor, request.SourceCallback)
	if err != nil {
		return nil, err
	}
	if input.NativeProfile != rules.NativeParticipantLifecycleVersion || input.NativeProgram == nil {
		return nil, fmt.Errorf("native source gateway actual profile unavailable")
	}
	return ai.PlanNativeParticipantFactoryResult(ctx, input, input.NativeProgram, request)
}
