package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestNativeSourceBarbarianYearRollPreservesPreFirstMissAndHit(t *testing.T) {
	_, runtime := barbarianFixture(t)
	start := ctp2rng.New(123)
	next := start
	draw := next.Next(10000)
	for _, tt := range []struct {
		name          string
		round, chance int
		hit           bool
		rng           ctp2rng.State
	}{
		{"pre-first", 19, 10000, false, start},
		{"equal is a miss", 20, draw, false, next},
		{"strict hit", 20, draw + 1, true, next},
		{"last only gates AddBarbarians", 350, draw + 1, true, next},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runtime.Risk.BarbarianChanceBPS = tt.chance
			after, hit, err := nativeSourceBarbarianYearRoll(int32(tt.round), start, runtime.Risk)
			if err != nil || hit != tt.hit || after != tt.rng {
				t.Fatalf("hit=%v draws=%d err=%v", hit, after.Calls, err)
			}
		})
	}
}

func TestNativeSourceAnnualBarbarianSiteUsesBoundedWorldSearch(t *testing.T) {
	state, runtime := barbarianFixture(t)
	state.Topology = &topology.Grid{Shape: topology.Flat, Width: 12, Height: 12}
	for n := range state.Players {
		state.Players[n].Controller = ControllerAI
	}
	wantRNG := *state.RetailRNG
	x, y := wantRNG.Next(12), wantRNG.Next(12)
	got, err := nativeSourceAnnualBarbarianSite(context.Background(), &state, runtime.Risk)
	if err != nil || got != fmtTile(x, y) || *state.RetailRNG != wantRNG {
		t.Fatalf("first hidden center=%q draws=%d err=%v", got, state.RetailRNG.Calls, err)
	}
	// Occupation/exploration isn't the visibility rule. Cover the entire map
	// with current sight, then consume exactly 400 pairs before giving up.
	state.Units = []Unit{{ID: "spotter", OwnerID: state.Players[0].ID, TileID: fmtTile(6, 6), VisibilityRange: 30}}
	before := state.RetailRNG.Calls
	got, err = nativeSourceAnnualBarbarianSite(context.Background(), &state, runtime.Risk)
	if err != nil || got != "" || state.RetailRNG.Calls-before != 800 {
		t.Fatalf("covered search center=%q draws=%d err=%v", got, state.RetailRNG.Calls-before, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before = state.RetailRNG.Calls
	if _, err = nativeSourceAnnualBarbarianSite(ctx, &state, runtime.Risk); !errors.Is(err, context.Canceled) || state.RetailRNG.Calls != before {
		t.Fatalf("cancelled search consumed RNG or lost cancellation: %v", err)
	}
}

func TestNativeSourceStartNewYearBirthsUsePhysicalRostersAndRollbackWithEndRound(t *testing.T) {
	ctx := context.Background()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	runtime.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
	runtime.NativePlayerContactsVersion = rules.NativePlayerContactsVersion
	runtime.UnitActionStateVersion = rules.OriginalUnitActionStateVersion
	runtime.Movement.Configured, runtime.Movement.RetailMovementVersion = true, 1
	runtime.Constants.SpecialActionMoveCost = 100
	runtime.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
	runtime.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
	runtime.NativeUnitResetVersion = rules.NativeUnitResetVersion
	runtime.PollutionDisabled = true
	year := -4000
	runtime.Calendar = rules.RuntimeCalendar{StartYear: &year, EpochTurn: 1, Periods: []rules.RuntimeCalendarPeriod{{YearsPerTurn: 50}}}
	var err error
	runtime.NativeTurnConstants, err = rules.CompileNativeTurnConstants([]byte("CITY_HEAL_RATE 1 NORMAL_HEAL_RATE 1 END_OF_GAME_YEAR_EARLY_WARNING 2000 END_OF_GAME_YEAR 2100"))
	if err != nil {
		t.Fatal(err)
	}
	_, barbarianRules := barbarianFixture(t)
	runtime.Risk, runtime.Units = barbarianRules.Risk, barbarianRules.Units
	runtime.Risk.FirstTurn, runtime.Risk.BarbarianChanceBPS, runtime.Risk.MaxSpontaneousBarbarians = 1, 10000, 2
	rawUnits := []byte("UNIT_WARRIOR { MaxHP 10\nMaxMovePoints 1\nVisionRange 2\nVisionClass Standard\nCanSee Standard }")
	runtime.NativeUnitVision, err = rules.CompileNativeUnitVision(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	begin, err := rules.CompileNativeUnitBegin(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	settlement, err := rules.CompileNativeUnitSettlement(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	hp, err := rules.CompileNativeUnitHealth(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	movement, err := rules.CompileNativeUnitMovement(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Units[0].ID, runtime.Units[0].NativeBegin, runtime.Units[0].NativeSettlement = "UNIT_WARRIOR", &begin[0], &settlement[0]
	runtime.Units[0].NativeHealth, runtime.Units[0].NativeMovement = &hp[0], &movement[0]
	runtime.Units[0].SourceIndex = 1
	runtime.Units[0].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand}
	runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// Empty script\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	runtime = mustNativeBirthRuntime(t, state)
	state.Barbarians = &BarbarianState{PlayerID: "neutral"}
	for _, s := range []NativeParticipantSetup{
		{PlayerID: "neutral", NationID: "nation-barbarian", CivilizationID: "BARBARIAN", NativeIndex: 0, Controller: ControllerAI, Gender: rules.NativeGenderMale},
		{PlayerID: "normal", NationID: "nation-normal", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerAI},
	} {
		state, err = ConstructNativeParticipant(ctx, state, s)
		if err != nil {
			t.Fatal(err)
		}
	}
	world, _ := barbarianFixture(t)
	state.Tiles = world.Tiles
	state.Topology = &topology.Grid{Shape: topology.Flat, Width: 12, Height: 12}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, init := range []func(*State) error{
		func(s *State) error { return InitializeNativeDiplomaticGenesis(s, program) },
		InitializeNativePhysicalOrder, InitializeNativeArmyRoster, InitializeNativeSourceTurn,
	} {
		if err := init(&state); err != nil {
			t.Fatal(err)
		}
	}
	// Seed 123 picks (6,4), then northwest to (5,3). The peer cannot see
	// the center but is inside the new unit's reciprocal discovery range.
	peer := Unit{ID: "peer", OwnerID: "normal", TileID: fmtTile(4, 2)}
	applyUnitDefinition(&peer, runtime.Units[0])
	state.Units = append(state.Units, peer)
	if err := NativePhysicalUnitAppended(&state, peer.ID); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceEvents(&state); err != nil {
		t.Fatal(err)
	}
	state.Units[0].Asleep = true
	// Unit fixture only: position the frontier at the second annual callback
	// after ChooseNextPlayer has selected neutral0, without simulating AI turns.
	h := state.NativeSourceTurn
	state.Phase.Turn, h.Turn = 2, 2
	h.Actor, h.Generation, h.Stage = "neutral", 10, NativeSourceStageCallback
	h.Events.SelectedActor, h.Events.Queue, h.Events.Consumed, h.Events.NextSerial = "neutral", []NativeSourceEvent{}, 2, 4
	h.Events.Current = &NativeSourceEvent{Serial: 3, Kind: NativeSourceEventEndTurn, Actor: "normal", Turn: 2, PlayerRound: 2, Callback: NativeSourceCallbackStartNewYear, CallbackOrdinal: 3, CallbackFrameGeneration: h.Generation}
	round := int32(1)
	nationForID(&state, "nation-barbarian").NativeParticipant.SourceRound = &round
	state.Phase.ActivePlayerIndex = 1
	ref, err := CurrentNativeSourceCallbackReference(state, "neutral", NativeSourceCallbackStartNewYear)
	if err != nil {
		t.Fatal(err)
	}
	for i := range state.Nations {
		n := state.Nations[i].NativeEconomy
		n.Ecology = &NativePlayerEcology{Version: NativePlayerEcologyVersion, OwnerID: n.OwnerID, RulesHash: hash, CreatedTurn: 1, Turn: 1, PollutionHistory: make([]int64, nativePollutionHistoryLength), EventHistory: make([]int64, nativeEventPollutionLength)}
	}
	initialRNG := ctp2rng.New(123)
	state.RetailRNG = &initialRNG
	session := &nativeSourceResolutionSession{state: &state, runtime: runtime, ctx: ctx, actor: "neutral", processing: true, purpose: nativeParticipantExecute}
	if err := session.startNativeSourceYear(ref); !errors.Is(err, ErrNativeEconomyUnavailable) {
		t.Fatalf("missing EndRound did not fail after the birth trial: %v", err)
	}
	if *state.RetailRNG != initialRNG || state.Barbarians.SpawnSequence != 0 || len(state.Units) != 1 || len(state.Armies) != 1 || !state.Units[0].Asleep || state.Units[0].NativeVision.Direct != 2 || *nationForID(&state, "nation-normal").NativeParticipant.ContactedPlayers != 0 || len(state.NativeSourceTurn.Events.Queue) != 0 {
		t.Fatal("failed year published a birth, visibility, contact, event or RNG prefix")
	}
	priorEnd := ref
	priorEnd.FrameTurn, priorEnd.PlayerRound, priorEnd.EventSerial, priorEnd.FrameGeneration = 1, 0, 2, 5
	state.Pollution = &PollutionState{History: make([]int64, 5), Native: &NativeWorldEcologyCache{CreatedTurn: 1, EndTurn: 1, BeginActors: []string{}, SourceEnd: &priorEnd}}
	if err := session.startNativeSourceYear(ref); err != nil {
		t.Fatal(err)
	}
	ids, err := SourceActorUnitRoster(state, "neutral")
	if err != nil || len(ids) != 1 || ids[0] != "barbarian-unit-1" {
		t.Fatal("missing actual unit birth", ids, err)
	}
	armies, err := SourceActorArmyRoster(state, "neutral")
	if err != nil || len(armies) != 1 || armies[0] != state.Units[1].ArmyID || state.Armies[1].NativeBegin == nil {
		t.Fatal("missing actual singleton army birth", armies, err)
	}
	born, peerVision := state.Units[1].NativeVision, state.Units[0].NativeVision
	if born == nil || peerVision == nil || born.Direct != 3 || born.Radar != 1 || peerVision.Direct != 3 || peerVision.Temporary != 3 || peerVision.Ever != 3 || peerVision.Radar != 2 {
		t.Fatalf("DoVision did not retain reciprocal masks: born=%+v peer=%+v", born, peerVision)
	}
	relation := relationForPlayers(state, "neutral", "normal")
	if *nationForID(&state, "nation-barbarian").NativeParticipant.ContactedPlayers != 2 || *nationForID(&state, "nation-normal").NativeParticipant.ContactedPlayers != 1 || relation == nil || !relation.Contact || state.Units[0].Asleep {
		t.Fatal("missing slot-zero ContactMade or detector wake-up")
	}
	frontier := state.NativeSourceTurn.Events
	if len(frontier.Queue) != 1 || frontier.Queue[0].Kind != NativeSourceEventCreatedArmy || frontier.Queue[0].SubjectID != armies[0] {
		t.Fatal("annual constructor did not tail-insert the actual CreatedArmy argument")
	}
	createdSerial := frontier.Queue[0].Serial
	// Chance, x, y, rank, count, direction; no other draw or phase rebirth.
	if state.RetailRNG.Calls != 6 || state.Phase.ActivePlayerIndex != 1 || len(state.Players) != 2 || state.Pollution.Native.SourceEnd == nil || *state.Pollution.Native.SourceEnd != ref {
		t.Fatal("unexpected RNG, active actor, or annual EndRound history")
	}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginTurn, Actor: "neutral", PlayerRound: 2}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	encodedFields, err := copyJSONValue(reflect.ValueOf(state))
	if err != nil {
		t.Fatal(err)
	}
	forged := encodedFields.Interface().(State)
	if err := nativeSourceCreatedArmyInputs(forged, forged.NativeSourceTurn.Events.Queue[0]); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("serialized queue and physical roster granted CreatedArmy execution: %v", err)
	}
	wrongSerial := state.NativeSourceTurn.Events.Queue[0]
	wrongSerial.Serial++
	if err := nativeSourceCreatedArmyInputs(state, wrongSerial); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("created army provenance accepted a different event: %v", err)
	}
	if err := session.drainNativeAnnualBarbarianArmies(); err != nil {
		t.Fatal(err)
	}
	if len(state.AIObservationTrace.annualBarbarianBirths) != 0 {
		t.Fatal("the callback did not consume its private birth provenance")
	}
	work := state.NativeSourceTurn.Scheduler.Slots[0].Work
	if len(work.NewSquads) != 1 || len(work.NewSquads[0].Agents) != 1 || work.NewSquads[0].Agents[0].ID != armies[0] || !work.NewSquads[0].Agents[0].Executable || len(work.SquadBirths) != 1 || work.SquadBirths[0].Callback == nil || work.SquadBirths[0].Callback.EventSerial != createdSerial || work.SquadBirths[0].Callback.Callback != NativeSourceCallbackCreatedArmyAI {
		t.Fatalf("actual CreatedArmy POST did not register the live army: %+v", work)
	}
	if q := state.NativeSourceTurn.Events.Queue; len(q) != 1 || q[0].Kind != NativeSourceEventBeginTurn {
		t.Fatal("annual callback did not leave neutral Begin at the FIFO head")
	}
}

func TestNativeSourceAnnualBarbarianSiteSingleHumanChecksOtherEmpireSight(t *testing.T) {
	state, _ := nativePipelineState(t)
	world, runtime := barbarianFixture(t)
	state.Tiles, state.Units = world.Tiles, nil
	state.Topology = &topology.Grid{Shape: topology.Flat, Width: 12, Height: 12}
	state.Cities[0].TileID = fmtTile(6, 6)
	for i := range state.Players {
		state.Players[i].Controller = ControllerAI
		if state.Players[i].ID == "player-a" {
			state.Players[i].Controller = ControllerHuman
		}
	}
	start := ctp2rng.New(123)
	withoutSpotter := start
	state.RetailRNG = &withoutSpotter
	center, err := nativeSourceAnnualBarbarianSite(context.Background(), &state, runtime.Risk)
	if err != nil || center == "" || withoutSpotter.Calls < 2 || withoutSpotter.Calls >= 4001 {
		t.Fatalf("single-human city walk did not find actual center: center=%q draws=%d err=%v", center, withoutSpotter.Calls, err)
	}
	state.Units = []Unit{{ID: "spotter", OwnerID: "player-b", TileID: fmtTile(6, 6), VisibilityRange: 30}}
	state.RetailRNG = &start
	center, err = nativeSourceAnnualBarbarianSite(context.Background(), &state, runtime.Risk)
	if err != nil || center != "" || start.Calls != 4001 {
		t.Fatalf("visible AI site slipped through single-human walk: center=%q draws=%d err=%v", center, start.Calls, err)
	}
}
