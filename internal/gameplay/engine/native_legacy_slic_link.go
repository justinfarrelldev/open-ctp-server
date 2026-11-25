package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// SlicEngine constructs empty private m_triggerLists. The released legacy
// LinkTriggerSymbols implementation is compiled out (#if 0); the closed source
// has no active caller of SlicEngine::AddTrigger. SLIC2 event callbacks and
// declared message boxes are separate mechanisms, not legacy registrations.
// This marker is retained only by the real first source-event constructor;
// missing old state stays UNKNOWN. It is not a body/factory permission seal.
const NativeLegacySlicLinkVersion = "ctp2-source-disabled-slic1-link-v1"

// Reports only the retained fresh legacy-list fact after current pin/frontier
// validation. No getter initializes history, runs a script, resolves a victory,
// grants a source callback or certifies that SLIC2 handlers are absent.
func nativeLegacyTriggerListsKnownEmpty(state State) bool {
	if state.NativeSourcePreflight || state.NativePhysicalOrderError != nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion {
		return false
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil || runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return false
	}
	return validateNativeSourceTurn(state, runtime) == nil
}
