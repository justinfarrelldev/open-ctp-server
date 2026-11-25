package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CityData::Initialize432 queues its initial population; founding does not
// execute ChangePopulation synchronously. This producer is available only in
// the actual ordinary physical body, never from a query or a caller frame.
func nativeSourceCityInitializationInputs(state State, actor string, population int, buildings []Building, r *rules.RuntimeRules, sources *Sources) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || population < 1 || int64(population) > math.MaxInt32 || len(buildings) != 0 || sources == nil || sources.nativeSourceSession == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	s := sources.nativeSourceSession
	// Bind against the private live execution root, not this value snapshot.
	ctor := s.state != nil && s.state.NativeSourceTurn == state.NativeSourceTurn && nativeSourceCityCtorBound(s.state, actor, s.cityCtorID, r, sources)
	if !ctor && (s.actor != actor || s.purpose != nativeParticipantExecute || s.command == nil || s.command.Type != CommandFoundCity || s.command.ActorPlayerID != actor || s.runtime == nil || s.runtime.ContentHash != r.ContentHash || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution) {
		return ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events
	if p.SelectedActor != actor || (!ctor && p.Current != nil) || p.Pause == NativeSourcePauseAwaitOutcome || population > MaxNativeSourceEvents-len(p.Queue)-1 || uint64(population)+1 > math.MaxUint64-p.NextSerial {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeMakePopScriptClosureAvailable(r) || !nativeSourceScriptsExcludeEvent(r, "OpenInitialCityInterface") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func queueNativeSourceInitialCityPopulation(ctx context.Context, state *State, actor, cityID string, population int, r *rules.RuntimeRules, sources *Sources) error {
	if ctx == nil || state == nil || r == nil || population < 1 || population >= MaxNativeSourceEvents || sources == nil || sources.nativeSourceSession == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c, ok := cityByID(*state, cityID)
	if !ok || c.OwnerID != actor || c.Population != 0 || c.NativeEconomy == nil || c.NativeEconomy.Size == nil || c.NativeEconomy.Size.Index != 0 || validateNativeCitySize(*c, r) != nil {
		return ErrNativeSourceFrameUnavailable
	}
	s := *sources.nativeSourceSession
	s.state, s.runtime, s.ctx, s.sources = state, r, ctx, *sources
	// Initialize adds every tail before the handler can quiesce. Preserve that
	// atomic sequence without forging processing=true for an ordinary body.
	events := make([]NativeSourceEvent, 0, population+1)
	for i := 0; i < population; i++ {
		events = append(events, NativeSourceEvent{Kind: NativeSourceEventMakePop, Actor: actor, SubjectID: cityID})
	}
	events = append(events, NativeSourceEvent{Kind: NativeSourceEventOpenInitialCityInterface, Actor: actor, SubjectID: cityID})
	return s.insertBatch(nativeSourceTail, events)
}

// InterfaceEvent.cpp56 is presentation only (optional local EditQueue window).
// The headless server still consumes the real tail at its actual FIFO position;
// it neither opens a client dialog nor changes simulation/selection authority.
func (s *nativeSourceResolutionSession) runOpenInitialCityInterfaceEvent() error {
	trial, checkOwned, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackOpenInitialCityInterface)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, ref.Callback, trial.actor); err != nil {
		return err
	}
	if !nativeSourceScriptsExcludeEvent(trial.runtime, "OpenInitialCityInterface") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
