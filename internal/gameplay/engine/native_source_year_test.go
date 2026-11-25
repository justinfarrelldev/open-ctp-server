package engine

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const sourceYearWarningScript = `messagebox '73EndOfGameTimeIsRunningOut' {
	Text(ID_END_OF_GAME_TIME_IS_RUNNING_OUT);
	Show();
	MessageType("CIVILIZATION");
}`

func nativeSourceYearFixture(t *testing.T, script string, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	_, risk := barbarianFixture(t)
	runtime.Risk = risk.Risk
	runtime.Risk.FirstTurn, runtime.Risk.BarbarianChanceBPS = 1, 0
	start := 2199
	// A deliberately different display epoch: the selected source round, not
	// the next Begin round or a direct server-turn calendar read, drives this.
	runtime.Calendar = rules.RuntimeCalendar{StartYear: &start, EpochTurn: 3, FinalTurn: 2, Periods: []rules.RuntimeCalendarPeriod{{YearsPerTurn: 1}}}
	runtime.PollutionDisabled = false
	runtime.Movement.Terrains = []rules.RuntimeTerrain{{ID: "TERRAIN_PLAINS", Cost: 1, Domains: []string{"land"}}, {ID: "TERRAIN_WATER_SHALLOW", Cost: 1, Domains: []string{"sea"}}}
	runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "year", TriggerLevels: []int64{1000}, DisasterTypes: []string{"POLLUTION_OZONE_DISASTER"}}}
	runtime.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
	for _, g := range runtime.NativeEconomy.Governments {
		runtime.NativeEconomy.PipelineGovernments = append(runtime.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: g.ID, PollutionCoefficient: 1})
	}
	runtime.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{AveragePollutionTurns: 5}
	runtime.NativeEconomy.WorldEcology = &rules.NativeWorldEcology{
		Version: rules.NativeWorldEcologyVersion, Meridians: make([]float64, 6), Ozone: make([]rules.NativeWorldOzoneBand, 7),
		Warming: []rules.NativeWarmingTransition{{From: "TERRAIN_PLAINS", To: "TERRAIN_WATER_SHALLOW"}}, RiverLength: 1, RiverCellWidth: 1, RiverCellHeight: 1,
	}
	var err error
	runtime.NativeTurnConstants, err = rules.CompileNativeTurnConstants([]byte("CITY_HEAL_RATE 1 NORMAL_HEAL_RATE 1 END_OF_GAME_YEAR_EARLY_WARNING 2200 END_OF_GAME_YEAR 2202"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte(script), nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, configure := range configure {
		configure(runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	runtime = mustNativeBirthRuntime(t, state)
	state.Barbarians = &BarbarianState{PlayerID: "neutral"}
	for _, setup := range []NativeParticipantSetup{
		{PlayerID: "neutral", NationID: "nation-barbarian", CivilizationID: "BARBARIAN", NativeIndex: 0, Controller: ControllerAI, Gender: rules.NativeGenderMale},
		{PlayerID: "normal", NationID: "nation-normal", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman, Gender: rules.NativeGenderFemale},
		{PlayerID: "robot", NationID: "nation-robot", CivilizationID: "CIV", NativeIndex: 2, Controller: ControllerAI, Gender: rules.NativeGenderFemale},
	} {
		state, err = ConstructNativeParticipant(context.Background(), state, setup)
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
		if err := init(&state); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range state.Nations {
		n.NativeEconomy.Ecology = &NativePlayerEcology{Version: NativePlayerEcologyVersion, OwnerID: n.NativeEconomy.OwnerID, RulesHash: hash, CreatedTurn: 1, Turn: 1, PollutionHistory: make([]int64, nativePollutionHistoryLength), EventHistory: make([]int64, nativeEventPollutionLength)}
	}
	nationForID(&state, "nation-normal").NativeEconomy.Ecology.PollutionHistory[0] = 5
	nationForID(&state, "nation-robot").NativeEconomy.Ecology.PollutionHistory[0] = 2
	state.Tiles = []Tile{{ID: "tile", Terrain: "TERRAIN_PLAINS", Pollution: 999}}
	state.Cities = []City{{ID: "city", OwnerID: "normal", TileID: "tile", Yields: Yield{Victory: 80}}}
	state.Pollution = &PollutionState{History: []int64{40, 40, 35, 30, 25}, Trend: rules.RetailPollutionTrendDownward, LastPollutionLevel: 47,
		Native: &NativeWorldEcologyCache{Version: NativeWorldEcologyCacheVersion, RulesHash: hash, CreatedTurn: 1, BeginTurn: 1, BeginActors: []string{"robot"}, EventTriggerNextRound: -2, NextLevel: 1}}
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	return state, runtime
}

// Set only the handoff frontier and world Begin clock; the test runs actual
// StartNewYear and, where needed, WorldBegin under the current EndTurn event.
func nativeSourceYearCallback(t *testing.T, state *State, runtime *rules.RuntimeRules, turn int) (*nativeSourceResolutionSession, NativeSourceCallbackReference) {
	t.Helper()
	state.Phase.Turn, state.Phase.ActivePlayerIndex = turn, 2
	h := state.NativeSourceTurn
	h.Turn, h.Actor, h.Generation, h.Stage = turn, "neutral", uint64(10*turn), NativeSourceStageCallback
	serial := uint64(10 * turn)
	h.Events.SelectedActor, h.Events.Queue, h.Events.Consumed, h.Events.NextSerial = "neutral", []NativeSourceEvent{}, serial-1, serial+1
	h.Events.Current = &NativeSourceEvent{Serial: serial, Kind: NativeSourceEventEndTurn, Actor: "robot", Turn: turn, PlayerRound: int32(turn), Callback: NativeSourceCallbackStartNewYear, CallbackOrdinal: 3, CallbackFrameGeneration: h.Generation}
	round := int32(turn - 1)
	nationForID(state, "nation-barbarian").NativeParticipant.SourceRound = &round
	state.Pollution.Native.BeginTurn, state.Pollution.Native.BeginActors = turn, []string{"robot"}
	ref, err := CurrentNativeSourceCallbackReference(*state, "neutral", NativeSourceCallbackStartNewYear)
	if err != nil {
		t.Fatal(err)
	}
	return &nativeSourceResolutionSession{state: state, runtime: runtime, ctx: context.Background(), actor: "neutral", processing: true, purpose: nativeParticipantExecute}, ref
}

func TestNativeSourceStartNewYearEnabledPollutionThenCalendarWarning(t *testing.T) {
	state, runtime := nativeSourceYearFixture(t, sourceYearWarningScript)
	startRNG := *state.RetailRNG
	for turn, history := range [][]int64{{47, 40, 40, 35, 30}, {54, 47, 40, 40, 35}} {
		session, ref := nativeSourceYearCallback(t, &state, runtime, turn+1)
		if err := session.startNativeSourceYear(ref); err != nil {
			t.Fatalf("StartNewYear selected round %d: %v", ref.PlayerRound, err)
		}
		p := state.Pollution
		if !reflect.DeepEqual(p.History, history) || p.Trend != rules.RetailPollutionTrendDownward || *p.Native.SourceEnd != ref || p.Native.EndTurn != turn+1 || p.LastPollutionLevel != 47 || p.Native.EventTriggerNextRound != -2 {
			t.Fatalf("EndRound shifted wrong state or performed WorldBegin early: %+v %+v", p, p.Native)
		}
		if turn == 0 && len(state.Notifications) != 0 {
			t.Fatal("warned using the incoming round before neutral Begin")
		}
	}
	want := Notification{ID: "game-time-warning:normal", PlayerID: "normal", Kind: "game.time_running_out", Turn: 2, ContentID: "ID_END_OF_GAME_TIME_IS_RUNNING_OUT"}
	if !reflect.DeepEqual(state.Notifications, []Notification{want}) || state.Terminal.Ended || state.Victory != (VictoryState{}) {
		t.Fatalf("want one human warning, no score finish: %+v %+v %+v", state.Notifications, state.Terminal, state.Victory)
	}
	startRNG.Next(10000)
	if *state.RetailRNG != startRNG || state.Cities[0].Yields.Victory != 80 || scoreWinner(state, runtime) != "normal" {
		t.Fatal("wrong RNG use or warning replaced existing score state with an annual score finish")
	}

	// Native Pollution::BeginTurn sees the new history only after the neutral
	// Begin is enqueued. It neither shifts that history nor advances the score.
	s := &nativeSourceResolutionSession{state: &state, runtime: runtime, ctx: context.Background(), actor: "neutral", processing: true, purpose: nativeParticipantExecute}
	if err := enterNativeSourceCallback(&state, NativeSourceCallbackEnqueueBegin); err != nil {
		t.Fatal(err)
	}
	if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginTurn, Actor: "neutral", PlayerRound: 2}); err != nil {
		t.Fatal(err)
	}
	if err := enterNativeSourceCallback(&state, NativeSourceCallbackWorldBegin); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "neutral", NativeSourceCallbackWorldBegin)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runSourceWorldBegin(ref, 2); err != nil {
		t.Fatal(err)
	}
	if p := state.Pollution; p.LastPollutionLevel != 61 || p.Native.EventTriggerNextRound != -3 || !reflect.DeepEqual(p.Native.BeginActors, []string{"robot", "neutral"}) || !reflect.DeepEqual(p.History, []int64{54, 47, 40, 40, 35}) || *state.RetailRNG != startRNG {
		t.Fatalf("WorldBegin did not consume the actual EndRound output: %+v %+v", p, p.Native)
	}

	// Reopen canonical JSON, then evict the presentation item. The once flag
	// must survive reload and retention independent of notifications.
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateNativeSourceYearWarning(state, runtime); err != nil {
		t.Fatalf("retained first warning rejected on reload: %v", err)
	}
	torn := state
	torn.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
	torn.NativeSourceTurn.YearWarning.EventSerial--
	if err := validateNativeSourceYearWarning(torn, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("warning detached from its source EndRound was accepted: %v", err)
	}
	torn.NativeSourceTurn.YearWarning = nil
	if err := validateNativeSourceYearWarning(torn, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("missing due warning history was accepted: %v", err)
	}
	state.Notifications = nil
	session, ref := nativeSourceYearCallback(t, &state, runtime, 3)
	if err := session.startNativeSourceYear(ref); err != nil || len(state.Notifications) != 0 {
		t.Fatalf("warning repeated after reload/eviction or annual did not run: %+v %v", state.Notifications, err)
	}
	startRNG.Next(10000)
	if state.Pollution.History[0] != 61 || *state.RetailRNG != startRNG {
		t.Fatal("repeated warning branch did not preserve annual pollution and RNG cadence")
	}
	if err := validateNativeSourceYearWarning(state, runtime); err != nil {
		t.Fatalf("later EndRound invalidated the retained first warning: %v", err)
	}

	session, ref = nativeSourceYearCallback(t, &state, runtime, 4)
	assertNativeSourceYearRollback(t, session, ref)
}

func TestNativeSourceRunNewYearMessagesRefusesUnjoinedSLIC(t *testing.T) {
	for _, script := range []string{"// absent warning", strings.Replace(sourceYearWarningScript, "Show();", "AddGold(42);", 1)} {
		state, runtime := nativeSourceYearFixture(t, script)
		session, ref := nativeSourceYearCallback(t, &state, runtime, 1)
		if err := session.startNativeSourceYear(ref); err != nil {
			t.Fatal(err)
		}
		session, ref = nativeSourceYearCallback(t, &state, runtime, 2)
		assertNativeSourceYearRollback(t, session, ref)
	}
}

func assertNativeSourceYearRollback(t *testing.T, session *nativeSourceResolutionSession, ref NativeSourceCallbackReference) {
	t.Helper()
	before, err := CanonicalStateJSON(*session.state)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.startNativeSourceYear(ref); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatalf("unsupported annual outcome should fail closed: %v", err)
	}
	after, err := CanonicalStateJSON(*session.state)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("failed year published a partial history, warning, RNG draw, or terminal result")
	}
}
