package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/mapview"
)

type lockedMapIntent func(State, LockedNativeDecisionInput) (NativeParticipantMapAnalysis, bool, error)

// WithLockedMapProjector installs an actor-only Map consumer for bound locked
// decisions. The only State-taking function in the pair is visibility-minted.
func WithLockedMapProjector[V any](s Sources, p mapview.Projector[State, LockedNativeDecisionInput, V], choose func(V, LockedNativeDecisionInput) (NativeParticipantMapAnalysis, error)) Sources {
	if choose == nil {
		s.mapIntent = nil
		return s
	}
	s.mapIntent = func(state State, h LockedNativeDecisionInput) (NativeParticipantMapAnalysis, bool, error) {
		var zero NativeParticipantMapAnalysis
		// The chooser may retain or mutate any projected slice. Project only
		// an owned image and decline if a field codec changed a value.
		detached, err := copyOwnedStateFields(state)
		if err != nil || !samePhysicalValue(reflect.ValueOf(detached), reflect.ValueOf(state)) {
			return zero, false, nil
		}
		view, ok, err := p.Project(detached, h)
		if err != nil || !ok {
			return zero, ok, err
		}
		analysis, err := choose(view, h)
		return analysis, true, err
	}
	return s
}

func (route *lockedNativeIntentRoute) chooseMap(origin *nativeParticipantProgressOrigin) (*NativeParticipantProgressAdmission, bool, error) {
	s, req := origin.state, origin.scope
	actor := req.Cursor.PlayerID
	p, ok := playerByIDValue(s, actor)
	if s.Phase.Mode != "sequential" || s.Terminal.Ended || s.NativeSourcePreflight || s.NativePhysicalOrderError != nil || s.AIObservationTrace != nil {
		return nil, false, nil
	}
	if !ok || p.Controller != ControllerAI || p.Lifecycle != PlayerActive || NativeSourceAIProposalRecipient(s) == actor {
		return nil, false, nil
	}
	if isBarbarianPlayer(s, actor) && (p.NativeIndex == nil || *p.NativeIndex != 0) {
		return nil, false, nil
	}
	if req.SourceCallback.Actor != actor || req.SourceCallback.RulesHash != req.RulesHash || req.SourceCallback.ProgramHash != req.CatalogHash {
		return nil, false, nil
	}
	analysis, ok, err := route.mapIntent(s, lockedDecisionInputHeader(req, s.AIControl.Version))
	if !ok || err != nil {
		return nil, ok, err
	}
	req.origin = origin
	a, err := NewNativeParticipantMapAdmission(req, analysis)
	return a, true, err
}
