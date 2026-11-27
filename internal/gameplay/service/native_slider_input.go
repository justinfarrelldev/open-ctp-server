package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// The partial projection is scoped to this synchronous slider factory only.
// The public driver, other callbacks and borrowed contexts still get full input.
func sliderFactoryInput(ctx context.Context, state engine.State, request engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref := request.SourceCallback
	if ctx != context.Background() || ref == nil || (ref.Callback != engine.NativeSourceCallbackBeginSliders && ref.Callback != engine.NativeSourceCallbackSliderSearch) || state.AIControl == nil || state.Terminal.Ended {
		return ai.ControllerInput{}, false
	}
	actor := request.Cursor.PlayerID
	p, ok := statePlayer(state, actor)
	if !ok || p.Controller != engine.ControllerAI || p.Lifecycle != engine.PlayerActive || engine.NativeSourceAIProposalRecipient(state) == actor {
		return ai.ControllerInput{}, false
	}
	view, ok := visibility.ReadOwnSliderPolicy(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	profile, program, err := view.Rules.NativeProgram()
	if err != nil || program == nil || profile != rules.NativeParticipantLifecycleVersion || view.Rules.SourceEventsVersion() != rules.NativeSourceEventsVersion {
		return ai.ControllerInput{}, false
	}
	in := ai.ControllerInput{
		Projection: view.Projection, GameID: state.AIControl.GameID, EventSequence: state.EventSequence, RulesHash: state.Rules.ContentHash,
		SourceCallback: view.Reference, NativeProfile: profile, NativeProgram: program, NativeSourceEventsVersion: view.Rules.SourceEventsVersion(),
	}

	readControllerWork(&in, state, actor)
	if ref.Callback == engine.NativeSourceCallbackSliderSearch {
		in.NativeEconomicSource = &preparedEconomicForecastSource{identity: in.Identity(), revision: state.Revision, turn: state.Phase.Turn, reader: &view}
	}
	return in, true
}
