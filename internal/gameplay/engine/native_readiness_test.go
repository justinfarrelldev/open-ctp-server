package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"strings"
	"testing"
)

func nativeReadinessState(t *testing.T, configure ...func(*rules.RuntimeNativeReadiness)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
		p := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64), Governments: []rules.NativeReadinessGovernment{}}
		for n, government := range runtime.Governments {
			p.Governments = append(p.Governments, rules.NativeReadinessGovernment{ID: government.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
		}
		for _, apply := range configure {
			apply(p)
		}
		runtime.NativeReadiness = p
	})
}

func TestSourceReadinessHPModifierGenuineFreshAndActualSetLevelBeginChronology(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, _ := nativeReadinessState(t)
			state.Players[0].Controller = controller
			if _, err := SourceReadinessHPModifier(state, "player-a"); err == nil {
				t.Fatal("missingrawhistory defaulted1")
			}
			if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			p := state.Nations[0].NativeEconomy.Readiness
			if p == nil || p.HPModifier != 1 || p.Delta != 0 || p.Level != "war" || p.TurnStarted != -1 || p.Begun {
				t.Fatal("realconstructor/AI084delta0", p)
			}
			command := fixtureCommand()
			command.Type = CommandSetReadiness
			command.Payload = []byte(`{"readiness":"peace"}`)
			next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			state = next
			value, err := SourceReadinessHPModifier(state, "player-a")
			if err != nil || value != 1 {
				t.Fatal("SetLevel recomputedHP beforeactualBegin", value, err)
			}
			if err := BeginNativeReadiness(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			value, err = SourceReadinessHPModifier(state, "player-a")
			if err != nil || value != .5 {
				t.Fatal("negative delta source immediate cap", value, err)
			}
			if err := SetNativeReadinessLevel(&state, "player-a", "alert", false); err != nil {
				t.Fatal(err)
			}
			state.Phase.Turn = 2
			if err := BeginNativeReadiness(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			value, err = SourceReadinessHPModifier(state, "player-a")
			if err != nil || math.Abs(value-.515) > 1e-14 {
				t.Fatal("rawcurrent .515 replacedbyroundedcentis/desired .8", value, err)
			}
			if err := SetNativeReadinessLevel(&state, "player-a", "war", false); err != nil {
				t.Fatal(err)
			}
			if math.Abs(state.Nations[0].NativeEconomy.Readiness.Delta-.01) > 1e-14 {
				t.Fatal("delta derivedfromcurrentHP notOLDdesiredtarget")
			}
			state.Phase.Turn = 3
			if err := BeginNativeReadiness(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			value, err = SourceReadinessHPModifier(state, "player-a")
			if err != nil || math.Abs(value-.525) > 1e-14 {
				t.Fatal("actualrawinterpolation", value, err)
			}
			before, _ := CanonicalStateJSON(state)
			if err := BeginNativeReadiness(&state, "player-a"); err == nil {
				t.Fatal("duplicateactualreadinessbegin")
			}
			after, _ := CanonicalStateJSON(state)
			if string(before) != string(after) {
				t.Fatal("duplicatecallbackmutation")
			}
			loaded, err := DecodeCanonicalStateJSON(before)
			if err != nil {
				t.Fatal(err)
			}
			value, err = SourceReadinessHPModifier(loaded, "player-a")
			if err != nil || math.Abs(value-.525) > 1e-14 {
				t.Fatal("restartlostrawcurrentHP", value, err)
			}
		})
	}
}

func TestSourceReadinessActualPlayerYearCallsBeginBeforeProductionAndQueriesDoNot(t *testing.T) {
	state, _ := nativeReadinessState(t)
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	value, err := SourceReadinessHPModifier(state, "player-a")
	if err != nil || value != .5 || !state.Nations[0].NativeEconomy.Readiness.Begun {
		t.Fatal("sourcePlayer1973 actualbegin missing", value, err)
	}
}

func TestSourceReadinessKnownZeroInvalidDivisorAndInvalidRaiseTurnsAreNotDefaultOne(t *testing.T) {
	state, _ := nativeReadinessState(t, func(p *rules.RuntimeNativeReadiness) {
		for n := range p.Governments {
			if p.Governments[n].ID == "GOV_NATIVE_TEST" {
				p.Governments[n].PeaceHP = 0
				p.Governments[n].TurnsToNewReadiness = 0
			}
		}
	})
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if value, err := SourceReadinessHPModifier(state, "player-a"); err != nil || value != 1 {
		t.Fatal("fresh knownHP wasrecomputedfromtarget0", value, err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Readiness.HPModifier != 0 {
		t.Fatal("explicit0 lost")
	}
	if _, err := SourceReadinessHPModifier(state, "player-a"); err == nil {
		t.Fatal("known0division becamefallback1")
	}
	before, _ := CanonicalStateJSON(state)
	if err := SetNativeReadinessLevel(&state, "player-a", "war", false); err == nil {
		t.Fatal("raise withsourceTurns0 division accepted")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejectedraise changedretainedrawcache")
	}
}

func TestSourceReadinessRawOvershootRetainedUntilFollowingActualCallback(t *testing.T) {
	state, _ := nativeReadinessState(t, func(p *rules.RuntimeNativeReadiness) {
		for n := range p.Governments {
			p.Governments[n].TurnsToNewReadiness = 3
			p.Governments[n].PeaceHP = .41
			p.Governments[n].AlertHP = .76
			p.Governments[n].WarHP = 1
		}
	})
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "alert", false); err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn = 2
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "war", false); err != nil {
		t.Fatal(err)
	}
	for turn := 3; turn <= 8; turn++ {
		state.Phase.Turn = turn
		if err := BeginNativeReadiness(&state, "player-a"); err != nil {
			t.Fatal(err)
		}
	}
	value, err := SourceReadinessHPModifier(state, "player-a")
	if err != nil || value <= 1 {
		t.Fatal("sourceone-callbackovershoot wasclamped", value, err)
	}
	state.Phase.Turn = 9
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	value, err = SourceReadinessHPModifier(state, "player-a")
	if err != nil || value != 1 {
		t.Fatal("nextactualcallback didn't source-cap", value, err)
	}
}

func TestSourceReadinessRejectsOldNilHistoryAndOwnsPointers(t *testing.T) {
	state, _ := nativeReadinessState(t)
	state.Revision = 7
	state.EventSequence = 12
	if err := InitializeNativeReadiness(&state, "player-a"); err == nil {
		t.Fatal("oldnil loadedcache fabricatedfreshrawHP")
	}
	state.Revision = 0
	state.EventSequence = 0
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeReadiness(&state, "player-a"); err == nil {
		t.Fatal("duplicatebirthreadiness reset")
	}
	clone := cloneStateForNormalization(state)
	clone.Nations[0].NativeEconomy.Readiness.HPModifier = .123456789
	if state.Nations[0].NativeEconomy.Readiness.HPModifier != 1 {
		t.Fatal("rawreadinesspointer aliased")
	}
	for _, kind := range []string{"version", "owner", "nation", "pin", "nan", "negative-turn", "future-start"} {
		copy := cloneStateForNormalization(state)
		p := copy.Nations[0].NativeEconomy.Readiness
		switch kind {
		case "version":
			p.Version = "bad"
		case "owner":
			p.OwnerID = "player-b"
		case "nation":
			p.NationID = "nation-b"
		case "pin":
			p.RulesHash = "bad"
		case "nan":
			p.HPModifier = math.NaN()
		case "negative-turn":
			p.Turn = -1
		case "future-start":
			p.TurnStarted = 999
		}
		if _, err := SourceReadinessHPModifier(copy, "player-a"); err == nil {
			t.Fatal("invalidboundrawcache admitted", kind)
		}
	}
}

func TestSourceReadinessStrictRawCacheEncodingAndReadonlyCurrentGetter(t *testing.T) {
	state, _ := nativeReadinessState(t)
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(state.Nations[0].NativeEconomy.Readiness)
	for _, bad := range []string{strings.Replace(string(raw), `"hp_modifier":1`, `"hp_modifier":null`, 1), strings.Replace(string(raw), `"delta":0`, `"delta":0,"delta":0`, 1), strings.Replace(string(raw), `"turn_started":-1`, `"turn_started":2147483648`, 1), strings.Replace(string(raw), `"begun":false`, `"begun":null`, 1), strings.Replace(string(raw), `"level":"war",`, ``, 1)} {
		var p NativeReadinessState
		if err := json.Unmarshal([]byte(bad), &p); err == nil {
			t.Fatal("ambiguous/null/overflow rawreadiness accepted", bad)
		}
	}
	before, _ := CanonicalStateJSON(state)
	for n := 0; n < 4; n++ {
		value, err := SourceReadinessHPModifier(state, "player-a")
		if err != nil || value != 1 {
			t.Fatal(value, err)
		}
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("readonlygetter consumed/interpolated rawhistory")
	}
}
