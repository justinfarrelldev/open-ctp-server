package ai

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Constructor identity stays immutable. Repeated policy invocations must match
// the actual engine's current source callback and its new Begin-owned cursor,
// never a logical turn guess or private work checkpoint increment.
func nativeControllerInvocationMatches(in ControllerInput) bool {
	c := in.Projection.OwnNativeParticipant
	if c == nil {
		return false
	}
	if c.Invocation == 1 && c.Turn == c.Genesis.Turn {
		return true
	}
	ref := in.SourceCallback
	return in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && ref != nil && ref.Version == rules.NativeSourceEventsVersion && ref.RulesHash == in.RulesHash && ref.ProgramHash == in.CatalogHash && ref.NativeIdentityHash == c.NativeIdentityHash && ref.Actor == c.PlayerID && ref.FrameTurn == c.Turn && c.Turn == in.Projection.Turn && c.Turn > c.Genesis.Turn && c.Invocation == uint64(c.Turn-c.Genesis.Turn)+1 && ref.ParticipantInvocation == c.Invocation && c.SourceRound != nil && ref.PlayerRound == *c.SourceRound && *c.SourceRound > 0
}
