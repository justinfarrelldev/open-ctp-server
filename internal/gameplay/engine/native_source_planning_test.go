package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceHybridPlanningReplayEndsSelectedHumanAndQueuesConflictBegin(t *testing.T) {
	state := nativeSourcePlanningHandoffFixture(t)
	sources := fixtureSources()
	initialConsumed := state.NativeSourceTurn.Events.Consumed
	apply := func(actor, id, kind string, payload []byte) []Event {
		t.Helper()
		next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: actor, ID: id, Type: kind, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		state = next
		return events
	}
	move := []byte(`{"unit_id":"mover","path":["t1"]}`)
	apply("planner", "move", CommandMoveUnit, move)
	apply("planner", "invalidated-by-move", CommandMoveUnit, move)
	if state.Units[0].TileID != "t0" || len(state.Policy.Queue) != 2 || state.Policy.Queue[0].NativePhysicalBinding == nil || state.Policy.Queue[1].NativePhysicalBinding == nil {
		t.Fatal("ordinary queue bindings were not retained before resolution")
	}
	apply("planner", "selected-early-end", CommandRoundComplete, nil)
	apply("conflict-first", "other-early-end", CommandRoundComplete, nil)
	if state.NativeSourceTurn.Events.Consumed != initialConsumed || nationForID(&state, "nation-planner").NativeEconomy.TurnFlags.LastEnd != nil {
		t.Fatal("an accepted early-end intent executed the source End prematurely")
	}
	events := apply("conflict-peer", "resolve", CommandRoundComplete, nil)
	if len(events) != 1 || events[0].Type != "turn.resolved" || events[0].ActorPlayerID != "conflict-peer" || events[0].CommandID != "resolve" || state.Units[0].TileID != "t1" || len(state.Policy.Queue) != 0 || len(state.Policy.EarlyEnds) != 0 {
		t.Fatalf("ordinary replay or receipt changed: %+v", events)
	}
	if batch := events[0].AIObservations; batch == nil || len(batch.Lifecycle) != 1 || batch.Lifecycle[0].Turn != 1 || batch.Lifecycle[0].Kind != "unit-changed" {
		t.Fatalf("successful replay did not retain its old-year body history: %+v", batch)
	}
	if len(state.Notifications) != 1 || state.Notifications[0].Kind != "order.rejected" || state.Notifications[0].CommandID != "invalidated-by-move" || state.Notifications[0].Turn != 1 {
		t.Fatalf("failed replay did not retain its old-year rejection: %+v", state.Notifications)
	}
	if state.Policy.Stage != turns.StageConflict || state.Phase.Turn != 1 || state.Phase.ResolutionLocked || state.AsTurnPolicyState().ActivePlayer() != "conflict-first" {
		t.Fatal("same-year hybrid handoff did not publish the conflict boundary")
	}
	oldPlayer := nationForID(&state, "nation-planner").NativeEconomy
	if flags := oldPlayer.TurnFlags; !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.EventKind != NativeSourceEventEndTurn || flags.LastEnd.Actor != "planner" || flags.LastEnd.FrameTurn != 1 || !oldPlayer.Ecology.Ended {
		t.Fatalf("actual selected Player.EndTurn did not run: %+v", flags)
	}
	frontier := state.NativeSourceTurn.Events
	if frontier.SelectedActor != "conflict-first" || frontier.Current != nil || frontier.Consumed != initialConsumed+1 || len(frontier.Queue) != 1 {
		t.Fatalf("source End did not hand off at its authentic frontier: %+v", frontier)
	}
	begin := frontier.Queue[0]
	if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "conflict-first" || begin.Turn != 1 || begin.PlayerRound != 1 || *nationForID(&state, "nation-conflict-first").NativeParticipant.SourceRound != 0 {
		t.Fatalf("next Begin was skipped or its round advanced without entry: %+v", begin)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&resumed); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(resumed, "conflict-first", NativeSourceCallbackPlayerBegin)
	if err != nil || ref.EventSerial != begin.Serial || ref.PlayerRound != 1 || ref.FrameTurn != 1 {
		t.Fatalf("handoff did not retain a callable Begin after reload: %+v (%v)", ref, err)
	}
}

func TestNativeSourceHybridPlanningReplayRejectsUnjoinedHandoffAtomically(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(*State)
		leave bool
		want  error
	}{
		{name: "selected actor owes conflict", edit: func(s *State) {
			s.Policy.Wars[0].B = "planner"
		}, want: ErrNativeSourceTurnCallbacksUnavailable},
		{name: "no conflict cannot wrap", edit: func(s *State) {
			s.Policy.Wars = nil
		}, want: ErrNativeSourceTurnCallbacksUnavailable},
		{name: "missing End ecology", edit: func(s *State) {
			nationForID(s, "nation-planner").NativeEconomy.Ecology = nil
		}, want: ErrNativeEconomyUnavailable},
		{name: "queued leave cannot request End", leave: true, want: ErrNativeSourceTurnCallbacksUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := nativeSourcePlanningHandoffFixture(t)
			if tc.edit != nil {
				tc.edit(&state)
			}
			selectedClose := CommandRoundComplete
			if tc.leave {
				selectedClose = CommandLeaveGame
			}
			sources := fixtureSources()
			apply := func(command Command) {
				t.Helper()
				var err error
				state, _, _, err = Apply(state, command, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
			}
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "move", ActorPlayerID: "planner", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)})
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "planner-early-end", ActorPlayerID: "planner", Type: selectedClose})
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "other-early-end", ActorPlayerID: "conflict-first", Type: CommandRoundComplete})
			before, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			oldIDs := sources.IDs.(*sequenceIDs).next
			_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "resolve", ActorPlayerID: "conflict-peer", Type: CommandRoundComplete}, state.Rules, sources)
			if !errors.Is(err, tc.want) || len(events) != 0 {
				t.Fatalf("unjoined closeout produced a receipt or wrong error: %v %v", err, events)
			}
			after, err := CanonicalStateJSON(state)
			if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
				t.Fatal("failed End trial leaked a queued body, RNG, event identity or policy mutation", err)
			}
		})
	}
}

func TestNativeSourceHybridConflictPassEndsSelectedHumanAndQueuesNextBegin(t *testing.T) {
	sources := fixtureSources()
	state := enterNativeSourceHybridConflictFixture(t, nativeSourcePlanningHandoffFixture(t), sources)
	before := state.NativeSourceTurn.Events.Consumed
	next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "conflict-pass", ActorPlayerID: "conflict-first", Type: CommandPass}, state.Rules, sources)
	if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded || events[0].ActorPlayerID != "conflict-first" || events[0].CommandID != "conflict-pass" {
		t.Fatalf("ordinary conflict PASS did not publish its own receipt: %v %v", err, events)
	}
	if next.Policy.Stage != turns.StageConflict || next.Policy.ComponentIndex != state.Policy.ComponentIndex || next.Phase.Turn != state.Phase.Turn || next.Phase.ResolutionLocked || next.AsTurnPolicyState().ActivePlayer() != "conflict-peer" {
		t.Fatal("ordinary conflict PASS changed phase/year instead of advancing the active conflict actor")
	}
	ended := nationForID(&next, "nation-conflict-first").NativeEconomy
	if flags := ended.TurnFlags; !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.Actor != "conflict-first" || flags.LastEnd.EventKind != NativeSourceEventEndTurn || flags.LastEnd.FrameTurn != state.Phase.Turn || !ended.Ecology.Ended {
		t.Fatalf("ordinary conflict PASS did not run the selected human's End: %+v", flags)
	}
	frontier := next.NativeSourceTurn.Events
	if frontier.SelectedActor != "conflict-peer" || frontier.Current != nil || frontier.Consumed != before+1 || len(frontier.Queue) != 1 {
		t.Fatalf("source End did not retain the next Begin: %+v", frontier)
	}
	begin := frontier.Queue[0]
	if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "conflict-peer" || begin.Turn != state.Phase.Turn || begin.PlayerRound != 1 || *nationForID(&next, "nation-conflict-peer").NativeParticipant.SourceRound != 0 {
		t.Fatalf("the next Begin did not retain its genuine old-round+1 arguments: %+v", begin)
	}

	positionNativeSourcePlanningAfterBegin(t, &next, "conflict-peer")
	assertNativeSourceConflictPassUnavailable(t, next, "conflict-peer", sources)
}

func TestNativeSourceHybridConflictPassCannotSkipAnInterveningSourceSlot(t *testing.T) {
	sources := fixtureSources()
	// The phase's next component member is conflict-peer, but the real source
	// next slot is conflict-bystander, who has no conflict subturn.
	state := enterNativeSourceHybridConflictFixture(t, nativeSourcePlanningHandoffFixture(t, "conflict-bystander"), sources)
	assertNativeSourceConflictPassUnavailable(t, state, "conflict-first", sources)
}

func assertNativeSourceConflictPassUnavailable(t *testing.T, state State, actor string, sources Sources) {
	t.Helper()
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	oldIDs := sources.IDs.(*sequenceIDs).next
	_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "unjoined-pass", ActorPlayerID: actor, Type: CommandPass}, state.Rules, sources)
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
		t.Fatalf("unjoined conflict PASS produced a receipt or wrong error: %v %v", err, events)
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
		t.Fatal("unjoined conflict PASS mutated the old frontier", err)
	}
}

func enterNativeSourceHybridConflictFixture(t *testing.T, state State, sources Sources) State {
	t.Helper()
	for _, actor := range state.Phase.ActivePlayerOrder {
		var err error
		state, _, _, err = Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: actor + "-ready", ActorPlayerID: actor, Type: CommandRoundComplete}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
	}
	if state.Policy.Stage != turns.StageConflict || state.AsTurnPolicyState().ActivePlayer() != "conflict-first" || state.NativeSourceTurn.Events.SelectedActor != "conflict-first" {
		t.Fatal("fixture did not enter hybrid conflict via the planning replay handoff")
	}
	positionNativeSourcePlanningAfterBegin(t, &state, "conflict-first")
	return state
}

func TestNativeSourceSequentialAndLongTurnPassStillQueueNextBegin(t *testing.T) {
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn} {
		t.Run(mode, func(t *testing.T) {
			state := nativeSourcePlanningHandoffFixture(t)
			state.Phase.Mode = mode
			next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "pass", ActorPlayerID: "planner", Type: CommandPass}, state.Rules, fixtureSources())
			if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded {
				t.Fatalf("ordinary PASS changed: %v %v", err, events)
			}
			f := next.NativeSourceTurn.Events
			if next.Phase.Turn != state.Phase.Turn || f.Consumed != state.NativeSourceTurn.Events.Consumed+1 || f.SelectedActor != "conflict-first" || len(f.Queue) != 1 || f.Queue[0].Kind != NativeSourceEventBeginTurn || f.Queue[0].Actor != f.SelectedActor {
				t.Fatalf("ordinary PASS lost its source handoff: %+v", f)
			}
		})
	}
}

// Component setup positions the first caller after its Begin prefix; this test
// concerns End and the pending Begin handoff, not the full country/Begin graph.
func nativeSourcePlanningHandoffFixture(t *testing.T, betweenConflictActors ...string) State {
	t.Helper()
	ctx := context.Background()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	runtime.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
	runtime.PollutionDisabled = true
	runtime.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion
	runtime.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
	for _, g := range runtime.NativeEconomy.Governments {
		runtime.NativeEconomy.PipelineGovernments = append(runtime.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: g.ID, PollutionCoefficient: 1})
	}
	runtime.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{AveragePollutionTurns: 5}
	runtime.NativeEconomy.WorldEcology = &rules.NativeWorldEcology{
		Version: rules.NativeWorldEcologyVersion, Meridians: make([]float64, 6), Ozone: make([]rules.NativeWorldOzoneBand, 7),
		Warming: []rules.NativeWarmingTransition{{From: "TERRAIN_PLAINS", To: "TERRAIN_WATER_SHALLOW"}}, RiverLength: 1, RiverCellWidth: 1, RiverCellHeight: 1,
	}
	runtime.Movement.Terrains = []rules.RuntimeTerrain{{ID: "TERRAIN_PLAINS", Cost: 1, Domains: []string{"land"}}, {ID: "TERRAIN_WATER_SHALLOW", Cost: 1, Domains: []string{"sea"}}}
	unitSource := ""
	for _, unit := range runtime.Units {
		unitSource += fmt.Sprintf("%s { MaxHP 10 }\n", unit.ID)
	}
	hp, err := rules.CompileNativeUnitHealth([]byte(unitSource))
	if err != nil {
		t.Fatal(err)
	}
	for i := range runtime.Units {
		runtime.Units[i].NativeHealth, runtime.Units[i].SourceIndex = &hp[i], i+1
	}
	runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// No EndTurn hooks\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeWorldUnion, err = rules.CompileNativeWorldUnion([]byte(`ENDGAME_PROCESSING_TOWER { TerrainImprovement TILEIMP_TEST }
ENDGAME_GAIA_COMPUTER {}
ENDGAME_POWER_SATELLITE {}`))
	if err != nil {
		t.Fatal(err)
	}
	runtime.TerrainImprovements = append(runtime.TerrainImprovements, rules.RuntimeTerrainImprovementDefinition{ID: "TILEIMP_TEST"})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	runtime = mustNativeBirthRuntime(t, state)
	state.Phase.Mode = turns.ModeHybrid
	state.Tiles = []Tile{{ID: "t0", X: 0, Terrain: "TERRAIN_PLAINS", Open: true}, {ID: "t1", X: 1, Terrain: "TERRAIN_PLAINS", Open: true}}
	actors := append([]string{"planner", "conflict-first"}, betweenConflictActors...)
	actors = append(actors, "conflict-peer")
	for i, actor := range actors {
		state, err = ConstructNativeParticipant(ctx, state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: i + 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, init := range []func(*State) error{
		func(s *State) error { return InitializeNativeDiplomaticGenesis(s, program) },
		InitializeNativePhysicalOrder, InitializeNativeSourceTurn, InitializeNativeSourceEvents,
	} {
		if err = init(&state); err != nil {
			t.Fatal(err)
		}
	}
	positionNativeSourcePlanningAfterBegin(t, &state, "planner")
	mover := Unit{ID: "mover", OwnerID: "planner", TileID: "t0"}
	if err = applyUnitDefinition(&mover, runtime.Units[0]); err != nil {
		t.Fatal(err)
	}
	mover.Movement = mover.MaxMovement
	state.Units = []Unit{mover}
	if err = NativePhysicalUnitAppended(&state, "mover"); err != nil {
		t.Fatal(err)
	}
	if err = InitializeNativeLifecycleJournal(&state, "planner"); err != nil {
		t.Fatal(err)
	}
	state.Policy.Wars = []TurnPolicyWar{{A: "conflict-first", B: "conflict-peer"}}
	return state
}

// Position the component fixture after its real queued Begin entry. These tests
// cover End dispatch, not the other callbacks needed to execute a full Begin.
func positionNativeSourcePlanningAfterBegin(t *testing.T, state *State, actor string) {
	t.Helper()
	runtime := mustNativeBirthRuntime(t, *state)
	if err := beginNativeSourceEvent(state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativePlayerTurnFlags(state, ref); err != nil {
		t.Fatal(err)
	}
	session := &nativeSourceResolutionSession{ctx: context.Background(), state: state, runtime: runtime, actor: actor, processing: true}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventPollutionTurn, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(state); err != nil {
		t.Fatal(err)
	}
	if err := session.runPollutionTurnEvent(); err != nil {
		t.Fatal(err)
	}
}
