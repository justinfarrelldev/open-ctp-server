package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// OwnFiscalPolicy is the detached observation for a fiscal callback before it
// needs ordinary action advice. It contains no action list or map facts.
type OwnFiscalPolicy struct {
	Identity              *engine.NativePlayerIdentity
	Cursor                *engine.NativeParticipantCursor
	DiplomaticParticipant *engine.NativeDiplomaticParticipant
	Rates                 *engine.OwnFiscalRatesProjection
	Reference             *engine.NativeSourceCallbackReference
	Rules                 engine.ControllerRulesView
	ProjectedRulesHash    string
}

// ReadOwnFiscalPolicy is only for a synchronous, non-borrowed factory read.
// Unsupported profiles and failed reads return to full projection for its error order.
func ReadOwnFiscalPolicy(state engine.State, actor string) (OwnFiscalPolicy, bool) {
	read, ok := prepareOwnPolicyInspection(state, actor)
	if !ok {
		return OwnFiscalPolicy{}, false
	}
	owner := read.owner
	return OwnFiscalPolicy{
		Cursor: owner.OwnNativeParticipant, Identity: owner.OwnNativeIdentity,
		DiplomaticParticipant: owner.OwnNativeDiplomaticParticipant, Rates: read.inspector.OwnFiscalRates(actor),
		Rules: read.rules, Reference: read.frontier.Reference, ProjectedRulesHash: state.Rules.ContentHash,
	}, true
}
