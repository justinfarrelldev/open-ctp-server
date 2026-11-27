package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Only the sealed plain-task branch consumes this partial view. Proposal
// responses and other matching offers have different policy dependencies.
func matchingTaskFactoryInput(ctx context.Context, state engine.State, req engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref := req.SourceCallback
	actor := req.Cursor.PlayerID
	if ref == nil || ref.Callback != engine.NativeSourceCallbackMatchResources || !canReadOwnPolicy(ctx, state, actor) {
		return ai.ControllerInput{}, false
	}
	view, ok := visibility.ReadOwnMatchingTask(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	in, ok := bindOwnPolicyInput(state, view.Projection, view.Rules, view.Reference)
	if !ok {
		return ai.ControllerInput{}, false
	}
	in.NativeMatchingTask = view.Task
	return in, true
}
