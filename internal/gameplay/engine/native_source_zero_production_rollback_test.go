package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestZeroProductionWarmLateRollback(t *testing.T) {
	path := os.Getenv("CTP_GOVERNOR_FRONTIER")
	if path == "" {
		t.Skip("requires entered Governor capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	run := func(warm bool) (State, error) {
		var state State
		if err := json.Unmarshal(raw, &state); err != nil {
			t.Fatal(err)
		}
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		s := nativeSourceResolutionSession{state: &state, runtime: runtime, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute, actor: state.NativeSourceTurn.Actor}

		var city *City
		for i := range state.Cities {
			if state.Cities[i].OwnerID == s.actor {
				city = &state.Cities[i]
				break
			}
		}
		if city == nil || len(city.Queue) == 0 || city.NativeEconomy.TurnState.LastBuildFront == nil {
			t.Fatal("requires queued domestic building")
		}
		head := city.Queue[0]
		definition, ok := runtime.ProductionDefinition(head.ID)
		if !ok || definition.OriginalDefense == nil {
			t.Fatal("requires native building definition")
		}
		producer := *city.NativeEconomy.TurnState.LastBuildFront
		h := state.NativeSourceTurn
		serial := h.Events.Current.Serial
		h.Events.Current = &NativeSourceEvent{Kind: NativeSourceEventCreateBuilding, Actor: s.actor, SubjectID: city.ID, Turn: producer.FrameTurn, PlayerRound: producer.PlayerRound, Serial: serial, Callback: NativeSourceCallbackCreateBuilding, CallbackFrameGeneration: h.Generation, BuildingSourceIndex: definition.OriginalDefense.SourceIndex}
		city.StoredProduction = head.Cost
		city.NativeEconomy.TurnState.BuildingBuild = &NativeSourceBuildingBuild{Producer: producer, CreateSerial: serial, EntryID: head.EntryID, BuildingID: head.ID, BuildingSourceIndex: int32(definition.OriginalDefense.SourceIndex), Cost: head.Cost}
		if err := s.runNativeSourceCreateBuilding(); err != nil {
			t.Fatal("actual CreateBuilding", err)
		}
		if err := beginNativeSourceEvent(&state); err != nil {
			t.Fatal("enter actual ZeroProduction", err)
		}
		if warm {
			s.sources.actorWriter = new(LockedActorWriter)
			if _, err := s.sources.actorWriter.savepointRecords(state, 0, nil); err != nil {
				t.Fatal(err)
			}
		}
		city, ok = cityByID(state, state.NativeSourceTurn.Events.Current.SubjectID)
		if !ok || city.StoredProduction == 0 {
			t.Fatal("requires actual funded completion")
		}
		// The first callback reference must admit; exhaustion is at the interface
		// ordinal, after both stock and the nested build receipt have been written.
		state.NativeSourceTurn.Generation = math.MaxUint64
		state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = math.MaxUint64
		if _, err := CurrentNativeSourceCallbackReference(state, s.actor, NativeSourceCallbackZeroProduction); err != nil {
			t.Fatal("initial admission", err)
		}
		before, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		root, receipt, fifo := city, city.NativeEconomy.TurnState, state.NativeSourceTurn.Events
		got := s.runNativeSourceZeroProduction()
		after, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || got.Error() != "native source frame generation exhausted" || !bytes.Equal(before, after) {
			t.Fatal("late rollback", got)
		}
		current, _ := cityByID(state, root.ID)
		if current != root || current.NativeEconomy.TurnState != receipt || state.NativeSourceTurn.Events != fifo {
			t.Fatal("parent graph replaced during refusal")
		}
		return state, got
	}
	cold, want := run(false)
	warm, got := run(true)
	if reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() || !reflect.DeepEqual(cold, warm) {
		t.Fatal("cold/warm refusal differs", got, want)
	}
}
