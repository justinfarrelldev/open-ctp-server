package engine

import "context"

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
