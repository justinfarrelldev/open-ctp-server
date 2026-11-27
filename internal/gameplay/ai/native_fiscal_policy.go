package ai

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// SettledNativeFiscalPolicy proves only the no-body branch. A changed rate must
// still look up an actual ordinary action; a missing field never means zero.
// The caller checks the request's revision, pins and old work against BOTH
// locked snapshots before this chooser. It does not admit the result.
func SettledNativeFiscalPolicy(view visibility.OwnFiscalPolicy, actor ControllerIdentity, version string, work *engine.AIPlayerWork, request engine.NativeParticipantProgressRequest) bool {
	ctx := context.Background()
	ref, c := view.Reference, view.Cursor
	if ref == nil || c == nil || view.Rates == nil || c.Pending != nil || request.SourceCallback == nil ||
		*request.SourceCallback != *ref || !reflect.DeepEqual(&request.Cursor, c) || view.Rules.SourceEventsVersion() != rules.NativeSourceEventsVersion ||
		view.ProjectedRulesHash != actor.RulesHash || version != engine.AIControllerVersion || validateControllerIdentity(actor) != nil {
		return false
	}
	var phase EarlyCadencePhase
	switch {
	case c.Phase == engine.NativeParticipantPhasePublicWorks && ref.Callback == engine.NativeSourceCallbackPublicWorks:
		phase = EarlyCadencePublicWorks
	case c.Phase == engine.NativeParticipantPhaseScience && ref.Callback == engine.NativeSourceCallbackScience:
		phase = EarlyCadenceScience
	default:
		return false
	}
	if !currentEarlyCountryCallback(ref, c, request.Turn, actor.RulesHash, actor.AIHash) {
		return false
	}
	profile, program, err := view.Rules.NativeProgram()
	if err != nil || profile != rules.NativeParticipantLifecycleVersion || program == nil || program.ContentHash() != actor.AIHash {
		return false
	}
	if _, err := controllerActorWorkRoot(ctx, actor, version, work, request.Turn); err != nil {
		return false
	}
	owner := nativePolicyOwner{
		ControllerIdentity: actor, Version: version, Work: work, Turn: request.Turn,
		Revision: request.Revision, EventSequence: request.Sequence, Cursor: c, Birth: view.Identity,
		DiplomaticParticipant: view.DiplomaticParticipant, NativeSourceEventsVersion: view.Rules.SourceEventsVersion(), SourceCallback: ref,
	}
	policy, err := nativePolicyAfterCadenceValidation(ctx, owner, program)
	if err != nil {
		return false
	}
	target, err := earlyFiscalTarget(view.Rates, actor.PlayerID, request.Revision, request.Turn, phase, policy)
	return err == nil && target.settled
}
