package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"strings"
	"testing"
)

func nativeUnitLifecyclePollutionState(t *testing.T, configure ...func(*rules.RuntimeNativeUnitLifecyclePollution)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
		p := &rules.RuntimeNativeUnitLifecyclePollution{Version: rules.NativeUnitLifecyclePollutionVersion, UnitsSourceHash: strings.Repeat("a", 64), Units: []rules.NativeUnitLifecyclePollution{}}
		for n, unit := range runtime.Units {
			row := rules.NativeUnitLifecyclePollution{ID: unit.ID, SourceIndex: n}
			if unit.ID == "UNIT_WARRIOR" {
				row.LaunchPollution = 100
				row.DeathPollution = 7
				row.LaunchDeclared = true
				row.DeathDeclared = true
			}
			p.Units = append(p.Units, row)
		}
		for _, apply := range configure {
			apply(p)
		}
		runtime.NativeUnitLifecyclePollution = p
	})
}

func TestNativeEventPollutionActualSingleSignedCounterAndCorrectedRawLaunchCallback(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, _ := nativeUnitLifecyclePollutionState(t)
			state.Players[0].Controller = controller
			appendPhysicalUnit(t, &state, "actual-launch", "player-a", state.Tiles[0].ID, 0)
			state.Units[0].TypeID = "UNIT_WARRIOR"
			beforeRNG, _ := CanonicalStateJSON(State{RNG: state.RNG})
			wallet := state.Nations[0].Gold
			if err := ApplyNativeUnitLaunchPollution(context.Background(), &state, "actual-launch"); err != nil {
				t.Fatal(err)
			}
			p := state.Nations[0].NativeEconomy.Ecology
			if p.EventHistory[0] != 100 {
				t.Fatal("AI086configuredrawLaunch100 replacedbyBOOL1/death7", p.EventHistory)
			}
			if err := AdjustNativeEventPollution(context.Background(), &state, "player-a", -109); err != nil {
				t.Fatal(err)
			}
			if p.EventHistory[0] != -9 {
				t.Fatal("sourcesignednegativeevent gotclamped", p.EventHistory)
			}
			afterRNG, _ := CanonicalStateJSON(State{RNG: state.RNG})
			if string(beforeRNG) != string(afterRNG) || state.Nations[0].Gold != wallet || len(state.Units) != 1 {
				t.Fatal("scalarcallback mutatedRNG/treasury/death")
			}
			raw, _ := CanonicalStateJSON(state)
			loaded, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Nations[0].NativeEconomy.Ecology.EventHistory[0] != -9 {
				t.Fatal("restart fabricatedsourceeventhistory")
			}
		})
	}
}

func TestNativeEventPollutionOverflowAndMissingCriticalHistoryRejectAtomically(t *testing.T) {
	state, _ := nativeUnitLifecyclePollutionState(t)
	state.Nations[0].NativeEconomy.Ecology.EventHistory[0] = math.MaxInt32
	before, _ := CanonicalStateJSON(state)
	if err := AdjustNativeEventPollution(context.Background(), &state, "player-a", 1); err == nil {
		t.Fatal("sourceUB signedoverflow notsafelyrejected")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("overflow mutation published")
	}
	state.Nations[0].NativeEconomy.Ecology = nil
	if err := AdjustNativeEventPollution(context.Background(), &state, "player-a", 1); err == nil {
		t.Fatal("oldmissinghistory synthesizedevent0")
	}
}

type nativeEventPollutionCancelContext struct {
	context.Context
	checks int
}

func (c *nativeEventPollutionCancelContext) Err() error {
	c.checks++
	if c.checks >= 3 {
		return context.Canceled
	}
	return nil
}
func TestNativeEventPollutionCriticalMissingMarkerCancellationAndKnownZeroRemainDistinct(t *testing.T) {
	state, _ := nativePhysicalWorldState(t)
	appendPhysicalUnit(t, &state, "old-marker-missing", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	before, _ := CanonicalStateJSON(state)
	if err := ApplyNativeUnitLaunchPollution(context.Background(), &state, "old-marker-missing"); err == nil {
		t.Fatal("oldmissingrawprofile becamegeneratedsource0")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejectedunknowncallback mutatedstate")
	}
	state, _ = nativeUnitLifecyclePollutionState(t)
	appendPhysicalUnit(t, &state, "launch", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	before, _ = CanonicalStateJSON(state)
	ctx := &nativeEventPollutionCancelContext{Context: context.Background()}
	if err := ApplyNativeUnitLaunchPollution(ctx, &state, "launch"); err != context.Canceled {
		t.Fatal("midcallbackcancel notreturned", err)
	}
	after, _ = CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("canceledsourceevent polluted/removed/published")
	}
	state, _ = nativeUnitLifecyclePollutionState(t, func(p *rules.RuntimeNativeUnitLifecyclePollution) {
		for n := range p.Units {
			if p.Units[n].ID == "UNIT_WARRIOR" {
				p.Units[n].LaunchPollution = 0
			}
		}
	})
	appendPhysicalUnit(t, &state, "explicit0", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	state.Nations[0].NativeEconomy.Ecology = nil
	if err := ApplyNativeUnitLaunchPollution(context.Background(), &state, "explicit0"); err != nil {
		t.Fatal("independentlyknown0 demandedirrelevantoldcounter", err)
	}
	if state.Nations[0].NativeEconomy.Ecology != nil {
		t.Fatal("known0 fabricated oldnumeric history")
	}
}

func TestNativeEventPollutionKnownDisabledDoesNotRequireIrrelevantOldRawOrEventMetadata(t *testing.T) {
	state, _ := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) { runtime.PollutionDisabled = true })
	appendPhysicalUnit(t, &state, "actual-disabled", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	state.Nations[0].NativeEconomy.Ecology = nil
	if err := ApplyNativeUnitLaunchPollution(context.Background(), &state, "actual-disabled"); err != nil {
		t.Fatal("knownpollutiondisabled requiredirrelevantrawmarker", err)
	}
	if err := AdjustNativeEventPollution(context.Background(), &state, "player-a", math.MaxInt32); err != nil {
		t.Fatal("disabledactualadjust requiredirrelevantcounter", err)
	}
	if state.Nations[0].NativeEconomy.Ecology != nil {
		t.Fatal("disabledcallback fabricatedhistory")
	}
}

func TestNativeUnitPollutionUnreachedLaunchHelperDoesNotInventOrdinarySpaceLaunchCharge(t *testing.T) {
	state, runtime := nativeUnitLifecyclePollutionState(t)
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: state.Tiles[0].ID, Population: 3}}
	if err := initializeNativeCityEconomy(&state, "home", runtime); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &state, "orbital", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	state.Units[0].Effects = append(state.Units[0].Effects, Effect{ID: "space", Kind: EffectSpaceLaunchTurns, Value: 2})
	command := fixtureCommand()
	command.Type = CommandSpaceLaunch
	command.Payload = mustPayload(t, spaceLaunchPayload{UnitID: "orbital", TargetTileID: state.Tiles[0].ID})
	next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 0 {
		t.Fatal("unreachedsourceUnit.Launch inventedchargeonactualLaunchUnitEvent")
	}
	if !next.Units[0].InSpace {
		t.Fatal("actualorbitbodydidnotexecute")
	}
}
