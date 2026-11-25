package engine

import "bytes"

// NativeBarbarianCountryAdviceAvailable is a read-only advertisement of an
// actual source country callback. It grants NO command admission. CtpAi::BeginTurn
// 1390–1446 runs government/taxes/research for robot0 too; the older server's
// generic barbarian command blacklist is not this original source policy.
func NativeBarbarianCountryAdviceAvailable(state State, actor, kind string) bool {
	p, known := playerByIDValue(state, actor)
	h := state.NativeSourceTurn
	if !known || p.NativeIndex == nil || *p.NativeIndex != 0 || p.Controller != ControllerAI || h == nil || h.Events == nil || h.Events.Current == nil || h.Events.Current.Kind != NativeSourceEventBeginTurn {
		return false
	}
	callback := h.Events.Current.Callback
	// Command/callback mismatch is decidable without decoding/cloning the
	// entire source/runtime graph for every unrelated advertised candidate.
	matches := false
	switch callback {
	case NativeSourceCallbackGovernment:
		matches = kind == CommandSetGovernment
	case NativeSourceCallbackPublicWorks:
		matches = kind == CommandSetPublicWorksRate
	case NativeSourceCallbackScience:
		matches = kind == CommandSetScienceRate
	case NativeSourceCallbackResearch:
		matches = kind == CommandSetResearch || kind == CommandSetResearchGoal || kind == CommandSetResearchObjectGoal
	case NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch:
		matches = kind == CommandSetSocialPolicy
	}
	if !matches {
		return false
	}
	_, err := CurrentNativeSourceCallbackReference(state, actor, callback)
	return err == nil
}

func nativeBarbarianCountryBodyAllowed(state State, command Command, sources Sources) bool {
	a := sources.nativeParticipantProgress
	if a == nil || !a.callbackBody || a.origin == nil || a.origin.scope.SourceCallback == nil || command.AI == nil || a.origin.scope.Command.ActorPlayerID != command.ActorPlayerID || a.origin.scope.Command.Type != command.Type || a.origin.scope.Command.ID != command.ID || !bytes.Equal(canonicalPayload(a.origin.scope.Command.Payload), canonicalPayload(command.Payload)) {
		return false
	}
	ref := *a.origin.scope.SourceCallback
	if err := ValidateNativeSourceCallbackReference(state, ref, ref.Callback, command.ActorPlayerID); err != nil {
		return false
	}
	return NativeBarbarianCountryAdviceAvailable(state, command.ActorPlayerID, command.Type)
}
