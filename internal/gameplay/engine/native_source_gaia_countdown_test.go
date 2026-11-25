package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeGaiaCountdownUsesLongestActivationAndDoesNotRestart(t *testing.T) {
	short, long := int32(3), int32(9)
	catalog := &rules.NativeWorldUnion{Objects: []rules.NativeWorldUnionObject{{TurnsToActivate: &short}, {TurnsToActivate: &long}, {}}}
	finish, err := nativeGaiaCompletionRound(-1, 100, catalog)
	if err != nil || finish != 109 {
		t.Fatalf("finish=%d, err=%v", finish, err)
	}
	next, err := nativeGaiaCompletionRound(finish, 105, catalog)
	if err != nil || next != finish {
		t.Fatalf("a second qualification restarted the countdown: %d, %v", next, err)
	}
	if _, err := nativeGaiaCompletionRound(-1, 1<<31-1, catalog); err == nil {
		t.Fatal("source round overflow did not fail closed")
	}
}

func TestNativeGaiaPlayerEndUsesRetainedDeadlineAndPrerequisites(t *testing.T) {
	for _, tc := range []struct {
		name         string
		round        int32
		towers       int32
		wantVictory  bool
		wantDeadline int32
	}{
		{"future", 8, 1, false, 9},
		{"due", 9, 1, true, 9},
		{"lost tower", 9, 0, false, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const actor = "owner"
			g := &rules.NativeGaiaObjectGetters{MinNeeded: 1}
			r := &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion, NativeWorldUnion: &rules.NativeWorldUnion{Objects: []rules.NativeWorldUnionObject{
				{ID: "ENDGAME_PROCESSING_TOWER", Gaia: g},
				{ID: "ENDGAME_GAIA_COMPUTER", Gaia: g},
				{ID: "ENDGAME_POWER_SATELLITE", Gaia: g},
			}}}
			state := State{Players: []Player{{ID: actor, NationID: "n"}}, Nations: []Nation{{ID: "n", NativeEconomy: &NativeNationEconomyState{OwnerID: actor, Gaia: &NativeGaiaControllerState{
				Version: NativeGaiaControllerStateVersion, Towers: tc.towers, Mainframes: 1, Satellites: 1, CompletedTurn: 9,
			}}}}}
			if err := finishNativePlayerGaia(&state, NativeSourceCallbackReference{Actor: actor, PlayerRound: tc.round}, r); err != nil {
				t.Fatal(err)
			}
			if state.Terminal.Ended != tc.wantVictory || state.Nations[0].NativeEconomy.Gaia.CompletedTurn != tc.wantDeadline {
				t.Fatalf("terminal=%+v, Gaia=%+v", state.Terminal, state.Nations[0].NativeEconomy.Gaia)
			}
			if tc.wantVictory && (state.Terminal.WinningPlayerID != actor || !state.Phase.ResolutionLocked) {
				t.Fatalf("terminal was not locked to the winning actor: %+v", state.Terminal)
			}
		})
	}
}
