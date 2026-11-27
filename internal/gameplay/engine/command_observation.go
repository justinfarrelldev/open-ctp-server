package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
)

// CommandObservationInspection borrows one post-Apply world. It is only for
// synchronous fog and display reads, never for authorizing writes. The borrowed
// world must not change while in use; the replacement Fog is supplied separately.
type CommandObservationInspection struct{ fog *Inspector }

// InspectCommandObservation admits the complete world before fog can overwrite
// even a single malformed visible row.
func InspectCommandObservation(state State) (*CommandObservationInspection, error) {
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, err
	}
	if err = validateStateWithRuntime(state, runtime); err != nil {
		return nil, err
	}
	return inspectAdmittedCommand(state, runtime)
}

func inspectAdmittedCommand(state State, runtime *rules.RuntimeRules) (*CommandObservationInspection, error) {
	fog, err := inspectorWithRuntime(context.Background(), state, runtime, nil)
	if err != nil {
		return nil, err
	}
	return &CommandObservationInspection{fog: fog}, nil
}

func (c *CommandObservationInspection) FogInspector() *Inspector { return c.fog }

// ViewerAfterFog prepares display inputs, not canonical storage or command
// authority. Only fog is replaced. Queues are freshly identified and no
// queue-, city-effect-, or fog-dependent inspection result is carried over.
func (c *CommandObservationInspection) ViewerAfterFog(fog []FogObservation) (State, *Inspector, error) {
	i := c.fog
	state := i.state
	state.Fog = fog
	if err := validateMapOverlaySnapshots(fog, i.runtime); err != nil {
		return State{}, nil, err
	}
	if err := validateFogTimers(context.Background(), fog); err != nil {
		return State{}, nil, err
	}
	queued, err := WithQueueIdentities(state)
	if err != nil {
		return State{}, nil, err
	}
	// PrepareTileInspections publishes replacement maps, never edits a published index.
	i.inspectionTilesMu.RLock()
	tiles := i.inspectionTiles
	i.inspectionTilesMu.RUnlock()
	return queued, &Inspector{state: queued, runtime: i.runtime, cities: i.cities, inspectionTiles: tiles}, nil
}

// World is the same read-only world as FogInspector, never a replacement supplied by the caller.
func (c *CommandObservationInspection) World() State { return c.fog.state }

// Only a direct terminal return of the outer command receives this destination.
// In particular it is not part of Sources, a command prefix or the returned Result.
type finalizedCommandObservation struct{ world *State }

// ApplyLockedObserving calls observe on the accepted graph before it can escape.
// The gateway observer is synchronous and read-only and must not poll injected
// clocks or contexts. Other exits and unrestricted submissions never invoke it;
// callers must use ordinary CommandObservation if it did not run.
func (p *LockedParticipantPublication) ApplyLockedObserving(ctx context.Context, owner actorbatch.Owner, d *LockedNativeDecision, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, verify func(AIEvidenceRequest) error, observe func(*CommandObservationInspection)) (State, []Event, Result, error) {
	if observe == nil {
		return p.ApplyLocked(ctx, owner, d, fog, cmd, pin, sources, verify)
	}
	var observation finalizedCommandObservation
	next, events, result, err := p.recordApply(ctx, d, sources, func() (State, []Event, Result, error) {
		return d.applyLocked(ctx, owner, fog, cmd, pin, sources, verify, &observation)
	})
	// The context is Background, so RNG continuation checks after finalize cannot
	// call user code. Do not run display work until those checks also succeeded.
	if err == nil && observation.world != nil {
		// If inspection cannot be prepared, preserve the ordinary observation error path.
		if inspector, e := inspectFinalizedCommand(*observation.world); e == nil {
			observe(inspector)
		}
	}
	return next, events, result, err
}

func inspectFinalizedCommand(state State) (*CommandObservationInspection, error) {
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, err
	}
	return inspectAdmittedCommand(state, runtime)
}
