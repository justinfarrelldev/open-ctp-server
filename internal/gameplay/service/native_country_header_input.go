package service

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// The specialized readers are synchronous and do not handle a proposal
// response, which takes precedence over the country callback.
func canReadOwnPolicy(ctx context.Context, state engine.State, actor string) bool {
	if ctx != context.Background() || state.Terminal.Ended || state.AIControl == nil {
		return false
	}
	p, ok := statePlayer(state, actor)
	return ok && p.Controller == engine.ControllerAI && p.Lifecycle == engine.PlayerActive && engine.NativeSourceAIProposalRecipient(state) != actor
}

func bindOwnPolicyInput(state engine.State, view visibility.Projection, r engine.ControllerRulesView, ref *engine.NativeSourceCallbackReference) (ai.ControllerInput, bool) {
	profile, program, err := r.NativeProgram()
	if err != nil || program == nil || profile != rules.NativeParticipantLifecycleVersion || r.SourceEventsVersion() != rules.NativeSourceEventsVersion {
		return ai.ControllerInput{}, false
	}
	in := ai.ControllerInput{
		Projection: view, GameID: state.AIControl.GameID, EventSequence: state.EventSequence, RulesHash: state.Rules.ContentHash,
		NativeProfile: profile, NativeProgram: program, SourceCallback: ref, NativeSourceEventsVersion: r.SourceEventsVersion(),
	}
	readControllerWork(&in, state, view.ViewerPlayerID)
	return in, true
}

func countryHeaderFactoryInput(ctx context.Context, state engine.State, req engine.NativeParticipantProgressRequest) (ai.ControllerInput, bool) {
	ref, actor := req.SourceCallback, req.Cursor.PlayerID
	if ref == nil || (ref.Callback != engine.NativeSourceCallbackBeginReadiness && ref.Callback != engine.NativeSourceCallbackPlayerEnd) || !canReadOwnPolicy(ctx, state, actor) {
		return ai.ControllerInput{}, false
	}
	view, r, ok := visibility.ReadOwnCountryHeader(state, actor, *ref)
	if !ok {
		return ai.ControllerInput{}, false
	}
	actual := *ref // The reader matched the complete current reference.
	return bindOwnPolicyInput(state, view, r, &actual)
}
