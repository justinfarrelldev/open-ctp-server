package engine

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func bombardOpportunityFixture() (State, *rules.RuntimeRules) {
	s := combatState()
	viewer := 1
	s.Players[1].NativeIndex = &viewer
	s.NativeSourceTurn = &NativeSourceTurnState{Version: rules.NativeTurnLifecycleVersion, RulesHash: s.Rules.ContentHash, Events: &NativeSourceEventFrontier{}}
	s.Policy.Wars = []TurnPolicyWar{{A: "player-a", B: "player-b"}}
	s.Cities = nil
	s.Units = s.Units[1:]
	unit := &s.Units[0]
	first := true
	unit.FirstMove = &first
	unit.NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 200.5}
	unit.Movement = 200
	unit.Domain, unit.BombRounds, unit.BombardRange, unit.VisibilityRange = DomainLand, 2, 1, 2
	unit.Strength, unit.Ranged = 1, 100
	unit.Effects = []Effect{{Kind: EffectCanBombardLand}}
	s.Units[1].Domain = DomainLand
	s.Units[1].NativeVision = &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: 1 << viewer}
	runtime := &rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion, Constants: rules.RuntimeConstants{SpecialActionMoveCost: 100, BombardKillPopulationPercent: 100}}
	unit.ActionState = NewUnitActionState(runtime)
	return s, runtime
}

func TestBombardAdjacentEnemiesChoosesOnlyObservedCurrentHostiles(t *testing.T) {
	s, _ := bombardOpportunityFixture()
	unit := s.Units[0]
	s.Cities = []City{{ID: "city-b", OwnerID: "player-b", TileID: "retreat", Population: 1}}
	s.Tiles[2].X, s.Tiles[2].Y = 1, 1 // Adjacent, including diagonals, not Manhattan range 1.
	offer := nativeSourceObservedBombardment(s, unit)
	if offer == nil || offer.TargetTileID != "b" || offer.targetUnitID != "defender" {
		t.Fatalf("visible enemy missing: %+v", offer)
	}
	s.Units[1].NativeVision.Direct = 0
	if got := nativeSourceObservedBombardment(s, unit); got != nil {
		t.Fatalf("tile fog or sight disclosed a concealed unit: %+v", got)
	}
	s.Units[1].NativeVision.Direct = 1 << 1
	s.Policy.Wars = nil
	if got := nativeSourceObservedBombardment(s, unit); got != nil {
		t.Fatalf("nonhostile unit chosen: %+v", got)
	}
}

func TestBombardOrderLockedVetoCannotInfluenceObserverChoice(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*State)
	}{
		{"hidden occupant", func(s *State) {
			s.Units = append(s.Units, Unit{ID: "hidden", OwnerID: "player-b", TileID: "b", Health: 10, Domain: DomainLand})
		}},
		{"hidden active defense", func(s *State) {
			s.Units = append(s.Units, Unit{ID: "hidden", OwnerID: "player-b", TileID: "retreat", Health: 10, Ranged: 10, ActiveDefenseRange: 2})
		}},
		{"potentially lethal rounds", func(s *State) { s.Units[1].Health = 2 }},
		{"counter-bombardment", func(s *State) {
			u := &s.Units[1]
			u.Effects = []Effect{{Kind: EffectCanCounterBombard}, {Kind: EffectCanBombardLand}}
			u.Ranged, u.BombardRange, u.BombRounds = 10, 1, 2
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := bombardOpportunityFixture()
			unit := s.Units[0]
			want := nativeSourceObservedBombardment(s, unit)
			if want == nil || want.requireLockedTarget(s, unit, r) != nil {
				t.Fatalf("safe bombardment not selectable/executable: %+v", want)
			}
			tc.edit(&s)
			if got := nativeSourceObservedBombardment(s, unit); got == nil || *got != *want {
				t.Fatalf("locked condition changed selection: got %+v, want %+v", got, want)
			}
			if err := want.requireLockedTarget(s, unit, r); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
				t.Fatalf("locked execution ignored %s: %v", tc.name, err)
			}
		})
	}
}

func TestBombardOrderSpendsSpecialActionAndMovementNotRounds(t *testing.T) {
	s, runtime := bombardOpportunityFixture()
	cmd := Command{ActorPlayerID: "player-a", Type: CommandBombard, Payload: []byte(`{"target_tile_id":"b","unit_id":"attacker-ranged"}`)}
	kind, raw, err := resolveBombard(&s, cmd, fixtureSources(), runtime, true)
	if err != nil || kind != EventBombarded || s.Units[1].Health != 2 {
		t.Fatalf("ordinary body did not deal the expected damage: %s %s %v", kind, raw, err)
	}
	unit := s.Units[0]
	if unit.NativeMovement.Current != 0 || *unit.FirstMove || !*unit.ActionState.UsedSpecial || unit.BombRounds != 2 || nativeSourceBombardActionReady(unit, runtime) {
		t.Fatalf("bombardment did not spend its turn's opportunity: %+v", unit)
	}
}

func TestBombardOpportunityNeverFallsBackToOrdinaryCityMutation(t *testing.T) {
	s, runtime := bombardOpportunityFixture()
	s.Units = s.Units[:1]
	s.Cities = []City{{ID: "city-b", OwnerID: "player-b", TileID: "b", Population: 2}}
	cmd := Command{ActorPlayerID: "player-a", Type: CommandBombard, Payload: []byte(`{"target_tile_id":"b","unit_id":"attacker-ranged"}`)}
	if _, _, err := resolveBombard(&s, cmd, fixtureSources(), runtime, true); err == nil || s.Cities[0].Population != 2 {
		t.Fatal("native field path fell back to a city mutation without native city callbacks")
	}
}

func TestBombardOrderBindsExactOneShotEventArguments(t *testing.T) {
	ref := NativeSourceCallbackReference{Callback: NativeSourceCallbackMatchResources, Actor: "player-a", FrameTurn: 3, PlayerRound: 2, EventSerial: 31, FrameGeneration: 36}
	id := NativeSourceBombardCommandID(ref)
	command := Command{Type: CommandBombard, ID: id, IdempotencyKey: id, ActorPlayerID: "player-a", AI: &AIWorkTransition{}}
	s := nativeSourceResolutionSession{actor: "player-a", command: &command, purpose: nativeParticipantExecute, bombardOrder: nativeSourceBombardOrder{
		ref: ref, serial: 32, offer: nativeSourceBombardOffer{NativeSourceBombardOpportunity: NativeSourceBombardOpportunity{ArmyID: "army-a", UnitID: "unit-a", TargetTileID: "b"}},
	}}
	event := NativeSourceEvent{Kind: NativeSourceEventBombardOrder, Actor: "player-a", SubjectID: "army-a", TargetTileID: "b", Serial: 32, Turn: 3, PlayerRound: 2}
	if err := s.nativeSourceBombardOrderInputs(event); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*NativeSourceEvent){
		func(e *NativeSourceEvent) { e.TargetTileID = "other" },
		func(e *NativeSourceEvent) { e.SubjectID = "another-army" },
		func(e *NativeSourceEvent) { e.Actor = "another-player" },
		func(e *NativeSourceEvent) { e.Serial++ },
		func(e *NativeSourceEvent) { e.PlayerRound-- },
		func(e *NativeSourceEvent) { e.Callback = NativeSourceCallbackEntrenchOrder },
	} {
		wrong := event
		mutate(&wrong)
		if err := s.nativeSourceBombardOrderInputs(wrong); err == nil {
			t.Fatalf("substituted BombardOrder was admitted: %+v", wrong)
		}
	}
	s.bombardOrder.result = json.RawMessage(`{}`)
	if err := s.nativeSourceBombardOrderInputs(event); err == nil {
		t.Fatal("executed order could replay")
	}
	state, runtime := bombardOpportunityFixture()
	if kind, _, err := applyBombard(&state, command, Sources{}, runtime); kind != "" || !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("command prefix substituted for locked original work: %q, %v", kind, err)
	}
}

// Exercise the actual GEV leaf from an already accepted order, not an AI driver
// or a hand-built combat result. Matching and the controller are not run here.
func TestBombardOrderRunsOrdinaryFieldWriterFromLiveQueueHead(t *testing.T) {
	state, runtime := nativeSourceYearFixture(t, "", func(r *rules.RuntimeRules) {
		r.UnitActionStateVersion = rules.OriginalUnitActionStateVersion
		r.Movement.Configured, r.Movement.RetailMovementVersion = true, 1
		r.Constants.SpecialActionMoveCost = 100
	})
	attacker := "robot"
	state.Phase.ActivePlayerIndex = 1
	h := state.NativeSourceTurn
	h.Stage, h.Actor, h.Generation = NativeSourceStageDispatch, attacker, 10
	cursor := nationForID(&state, "nation-robot").NativeParticipant
	round := int32(1)
	cursor.SourceRound = &round
	state.Tiles = append(state.Tiles, Tile{ID: "origin", X: 1, Terrain: TerrainPlains})
	first := true
	state.Units = []Unit{{ID: "battery", OwnerID: attacker, ArmyID: "army", TileID: "origin", Domain: DomainLand, Health: 10, MaxHealth: 10, Movement: 200, NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 200}, FirstMove: &first, ActionState: NewUnitActionState(runtime), Ranged: 20, BombRounds: 2, BombardRange: 1, Effects: []Effect{{Kind: EffectCanBombardLand}}}}
	state.Armies = []Army{{ID: "army", OwnerID: attacker, UnitIDs: []string{"battery"}, NativeBegin: &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}}
	state.Cities = nil
	state.Units = append(state.Units, Unit{ID: "defender", OwnerID: "normal", TileID: "tile", Domain: DomainLand, Health: 10, MaxHealth: 10})
	state.Policy.Wars = []TurnPolicyWar{{A: "normal", B: attacker}}
	h.Events.SelectedActor = attacker
	h.Events.NextSerial, h.Events.Consumed = 3, 1
	h.Events.Queue = []NativeSourceEvent{{Kind: NativeSourceEventBombardOrder, Actor: attacker, SubjectID: "army", TargetTileID: "tile", Serial: 2, Turn: state.Phase.Turn, PlayerRound: round}}
	ref := NativeSourceCallbackReference{Version: rules.NativeSourceEventsVersion, RulesHash: state.Rules.ContentHash, ProgramHash: runtime.NativeController.CatalogHash, NativeIdentityHash: cursor.NativeIdentityHash, Callback: NativeSourceCallbackMatchResources, Actor: attacker, FrameTurn: state.Phase.Turn, PlayerRound: round, EventSerial: 1, FrameGeneration: 9, ParticipantInvocation: cursor.Invocation}
	id := NativeSourceBombardCommandID(ref)
	cmd := Command{Type: CommandBombard, ID: id, IdempotencyKey: id, ActorPlayerID: attacker, AI: &AIWorkTransition{}, Payload: []byte(`{"target_tile_id":"tile","unit_id":"battery"}`)}
	session := nativeSourceResolutionSession{actor: attacker, state: &state, runtime: runtime, ctx: context.Background(), sources: fixtureSources(), command: &cmd, purpose: nativeParticipantExecute, processing: true, bombardOrder: nativeSourceBombardOrder{ref: ref, serial: 2, offer: nativeSourceBombardOffer{NativeSourceBombardOpportunity: NativeSourceBombardOpportunity{ArmyID: "army", UnitID: "battery", TargetTileID: "tile"}, targetUnitID: "defender", targetOwner: "normal"}}}
	if err := beginNativeSourceEvent(&state); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("saved event without live ownership could execute: %v", err)
	}
	if err := beginNativeSourceEvent(&state, &session); err != nil {
		t.Fatal(err)
	}
	before := *state.RetailRNG
	if err := session.runNativeSourceBombardOrder(); err != nil {
		t.Fatal(err)
	}
	if state.NativeSourceTurn.Events.Current != nil || state.NativeSourceTurn.Events.Consumed != 2 || session.bombardOrder.result == nil || !state.Armies[0].NativeBegin.ExecutedThisTurn || state.Units[0].Movement != 0 || *state.RetailRNG == before {
		t.Fatalf("no ordinary write and real event consumption: result=%s army=%+v unit=%+v", session.bombardOrder.result, state.Armies[0], state.Units[0])
	}
}
