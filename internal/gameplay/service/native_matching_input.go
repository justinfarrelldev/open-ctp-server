package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Only the sealed plain-task branch consumes this partial view. Proposal
// responses and other matching offers have different policy dependencies.
func matchingTaskFactoryInput(ctx context.Context, state engine.State, req engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref := req.SourceCallback
	if ctx != context.Background() || ref == nil || ref.Callback != engine.NativeSourceCallbackMatchResources || state.AIControl == nil || state.Terminal.Ended {
		return ai.ControllerInput{}, false
	}
	actor := req.Cursor.PlayerID
	p, ok := statePlayer(state, actor)
	if !ok || p.Controller != engine.ControllerAI || p.Lifecycle != engine.PlayerActive || engine.NativeSourceAIProposalRecipient(state) == actor {
		return ai.ControllerInput{}, false
	}
	view, ok := visibility.ReadOwnMatchingTask(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	profile, program, err := view.Rules.NativeProgram()
	if err != nil || program == nil || profile != rules.NativeParticipantLifecycleVersion || view.Rules.SourceEventsVersion() != rules.NativeSourceEventsVersion {
		return ai.ControllerInput{}, false
	}
	in := ai.ControllerInput{Projection: view.Projection, GameID: state.AIControl.GameID, RulesHash: state.Rules.ContentHash, EventSequence: state.EventSequence, NativeProfile: profile, NativeProgram: program, SourceCallback: view.Reference, NativeSourceEventsVersion: view.Rules.SourceEventsVersion(), NativeMatchingTask: view.Task}
	readControllerWork(&in, state, actor)
	return in, true
}
