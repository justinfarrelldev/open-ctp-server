package engine

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// InitializeNativeSourceCityPopulation is the unpaused, pre-first-Begin portion
// of CityData::Initialize. It is a genuine new-game constructor, not a query,
// load repair, ordinary AI body, callback grant or a current-census initializer.
// AddEvent really processes before returning outside an event: each MakePop
// and its children complete before the next population/UI AddEvent call.
func InitializeNativeSourceCityPopulation(ctx context.Context, state *State, cityID string, population int) (*AIObservationBatch, error) {
	var observations *AIObservationBatch
	err := initializeNativeSourceCityPopulation(ctx, state, cityID, population, &observations)
	return observations, err
}

func initializeNativeSourceCityPopulation(ctx context.Context, state *State, cityID string, population int, observations **AIObservationBatch) error {
	if ctx == nil || state == nil || population < 1 || population > (MaxNativeSourceEvents-1)/2 || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || state.NativeSourcePreflight || state.AIObservationTrace != nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Generation != 1 || state.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin || state.NativeSourceTurn.Events != nil {
		return fmt.Errorf("initial population requires fresh pre-event source construction: %w", ErrNativeSourceFrameUnavailable)
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || !nativeMakePopScriptClosureAvailable(runtime) || !nativeSourceScriptsExcludeEvent(runtime, "OpenInitialCityInterface") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	city, ok := cityByID(*state, cityID)
	if !ok || city.Population != 0 || city.NativeEconomy == nil || city.NativeEconomy.Size == nil || city.NativeEconomy.Size.Index != 0 || validateNativeCitySize(*city, runtime) != nil {
		return fmt.Errorf("initial population requires actual zero city constructor: %w", ErrNativeSourceFrameUnavailable)
	}
	for _, player := range state.Players {
		cursor, err := nativeParticipantCursorFor(*state, player.ID, runtime)
		if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 {
			return fmt.Errorf("initial population cannot replay a begun player: %w", ErrNativeSourceFrameUnavailable)
		}
		if err := physicalBirthAtCurrent(*state, player.ID); err != nil {
			return err
		}
	}
	before, err := nativeWorldRuntimeSnapshot(*state, runtime)
	if err != nil {
		return err
	}
	copied, err := copyJSONValue(reflect.ValueOf(*state))
	if err != nil {
		return err
	}
	owned := copied.Interface().(State)
	prepared := rules.CloneRuntimeRules(*runtime)
	if err = ctx.Err(); err != nil {
		return err
	}
	ownedCity, _ := cityByID(owned, cityID)
	owner := ownedCity.OwnerID
	owned.NativeSourceTurn = cloneNativeSourceTurn(owned.NativeSourceTurn)
	owned.NativeSourceTurn.Events = &NativeSourceEventFrontier{Version: rules.NativeSourceEventsVersion, LegacyTriggerLinkVersion: NativeLegacySlicLinkVersion, NextSerial: 2, SelectedActor: owner, Queue: []NativeSourceEvent{{Serial: 1, Kind: NativeSourceEventMakePop, Actor: owner, SubjectID: cityID, Turn: 1, PlayerRound: 0}}}
	if err = enterNativeSourceFrameContext(ctx, &owned, NativeSourceStageDispatch, owner, &prepared); err != nil {
		return fmt.Errorf("initial population dispatch: %w", err)
	}
	session := &nativeSourceResolutionSession{state: &owned, runtime: &prepared, ctx: ctx, actor: owner, purpose: nativeParticipantConstructCity, initialCityID: cityID}
	if admitted, err := session.runInline(); err != nil {
		return fmt.Errorf("initial population source callback: %w", err)
	} else if admitted != nil {
		return ErrNativeSourceFrameUnavailable
	}
	for i := 1; i < population; i++ {
		if err = session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventMakePop, Actor: owner, SubjectID: cityID}); err != nil {
			return err
		}
	}
	if err = session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventOpenInitialCityInterface, Actor: owner, SubjectID: cityID}); err != nil {
		return err
	}
	if owned.NativeSourceTurn.Events.Current != nil || len(owned.NativeSourceTurn.Events.Queue) != 0 || owned.NativeSourceTurn.Events.Consumed > math.MaxUint64-1 {
		return ErrNativeSourceFrameUnavailable
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*state, runtime)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) {
		return ErrNativeSourceFrameUnavailable
	}
	batch := takeAIObservationBatch(&owned)
	*state = owned
	*observations = batch
	return nil
}

// This check is private execution ownership. Serialized round0 data is never a
// right to execute a constructor from an ordinary read/command session.
func (s *nativeSourceResolutionSession) permitsInitialCityEvent(event NativeSourceEvent) bool {
	if s == nil || s.purpose != nativeParticipantConstructCity || s.command != nil || s.initialCityID == "" || s.state == nil || s.state.Revision != 0 || s.state.EventSequence != 0 || s.state.Phase.Turn != 1 || event.PlayerRound != 0 || event.Actor != s.actor || event.SubjectID != s.initialCityID {
		return false
	}
	switch event.Kind {
	case NativeSourceEventMakePop, NativeSourceEventCityInfluenceChanged, NativeSourceEventOpenInitialCityInterface:
		return true
	}
	return false
}
