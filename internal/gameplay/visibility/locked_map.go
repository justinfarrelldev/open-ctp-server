package visibility

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/mapmint"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/mapview"
)

type LockedMapView struct {
	Projection Projection
	Program    rules.OriginalAIProgram
}

func LockedMapProjector() mapview.Projector[engine.State, engine.LockedNativeDecisionInput, LockedMapView] {
	return mapview.New(mapmint.New(), projectLockedMap)
}

func projectLockedMap(state engine.State, h engine.LockedNativeDecisionInput) (LockedMapView, bool, error) {
	var zero LockedMapView
	p, r, read, err := ProjectControllerFrontier(context.Background(), state, h.Callback.Actor)
	if err != nil {
		return zero, true, err
	}
	if read == nil || r.SourceEventsVersion() != rules.NativeSourceEventsVersion {
		return zero, false, nil
	}
	if read.ReferenceError != nil {
		return zero, true, read.ReferenceError
	}
	if read.Reference == nil || *read.Reference != h.Callback {
		return zero, false, nil
	}
	profile, program, err := r.NativeProgram()
	if err != nil {
		return zero, true, err
	}
	if profile != rules.NativeParticipantLifecycleVersion || program == nil || !reflect.DeepEqual(p.OwnNativeParticipant, &h.Cursor) || p.Revision != h.Revision || p.Turn != h.Turn {
		return zero, false, nil
	}
	// The static program exposes owned reads; copy its shell so assigning
	// a new program through the DTO cannot replace the cached program.
	return LockedMapView{Projection: p, Program: *program}, true, nil
}
