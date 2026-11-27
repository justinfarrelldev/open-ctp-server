package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// The partial projection is scoped to this synchronous slider factory only.
// The public driver, other callbacks and borrowed contexts still get full input.
func sliderFactoryInput(ctx context.Context, state engine.State, request engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref := request.SourceCallback
	actor := request.Cursor.PlayerID
	if ref == nil || (ref.Callback != engine.NativeSourceCallbackBeginSliders && ref.Callback != engine.NativeSourceCallbackSliderSearch) || !canReadOwnPolicy(ctx, state, actor) {
		return ai.ControllerInput{}, false
	}
	view, ok := visibility.ReadOwnSliderPolicy(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	in, ok := bindOwnPolicyInput(state, view.Projection, view.Rules, view.Reference)
	if !ok {
		return ai.ControllerInput{}, false
	}
	if ref.Callback == engine.NativeSourceCallbackSliderSearch {
		in.NativeEconomicSource = &preparedEconomicForecastSource{identity: in.Identity(), revision: state.Revision, turn: state.Phase.Turn, reader: &view}
	}
	return in, true
}
