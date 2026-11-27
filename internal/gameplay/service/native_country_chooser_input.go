package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func countryChooserFactoryInput(ctx context.Context, state engine.State, req engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref, actor := req.SourceCallback, req.Cursor.PlayerID
	if ref == nil || (ref.Callback != engine.NativeSourceCallbackGovernment && ref.Callback != engine.NativeSourceCallbackResearch) || !canReadOwnPolicy(ctx, state, actor) {
		return ai.ControllerInput{}, false
	}
	view, r, ok := visibility.ReadOwnCountryChooser(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	actual := *ref
	return bindOwnPolicyInput(state, view, r, &actual)
}
