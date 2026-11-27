package visibility

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
)

// CommandObservation records post-command sight and produces the ordinary full
// viewer receipt without yielding to a clock, source callback or context poll
// supplied by the caller. before has the same contract as UpdateAfterCommand.
func CommandObservation(before, after engine.State, kind, playerID string) (engine.State, []byte, error) {
	inspector, err := engine.InspectCommandObservation(after)
	if err != nil {
		return engine.State{}, nil, fmt.Errorf("updating gameplay visibility: %w", err)
	}
	return observeInspectedCommand(before, inspector, kind, playerID)
}

// ObserveLockedCommand is the private gateway's synchronous observer. It reads
// only the inspected world, never a caller-supplied replacement.
func ObserveLockedCommand(owner actorbatch.Owner, before engine.State, inspector *engine.CommandObservationInspection, kind, playerID string) (engine.State, []byte, error) {
	if !owner.IsLocked() {
		return engine.State{}, nil, engine.ErrNativeSourceFrameUnavailable
	}
	return observeInspectedCommand(before, inspector, kind, playerID)
}

func observeInspectedCommand(before engine.State, inspector *engine.CommandObservationInspection, kind, playerID string) (engine.State, []byte, error) {
	after, err := updateCommandFog(before, inspector.World(), kind, inspector.FogInspector())
	if err != nil {
		return engine.State{}, nil, fmt.Errorf("updating gameplay visibility: %w", err)
	}
	projection, err := commandViewerProjection(inspector, after.Fog, playerID)
	if err != nil {
		return engine.State{}, nil, fmt.Errorf("projecting gameplay result: %w", err)
	}
	return after, projection, nil
}

func commandViewerProjection(inspector *engine.CommandObservationInspection, fog []engine.FogObservation, playerID string) ([]byte, error) {
	if playerID == "" {
		return nil, fmt.Errorf("viewer player is required")
	}
	ctx := context.Background()
	state, viewer, err := inspector.ViewerAfterFog(fog)
	if err != nil {
		return nil, err
	}
	projection, err := projectInspectedViewer(ctx, state, playerID, nil, viewer)
	if err != nil {
		return nil, err
	}
	return json.Marshal(projection)
}
