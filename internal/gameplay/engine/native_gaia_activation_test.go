package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestHumanGaiaActivationUsesSelectedRoundAndIsNotRepeatable(t *testing.T) {
	s, r := nativeHumanGaiaFixture(t)
	command := Command{Type: CommandActivateGaia, ActorPlayerID: "normal", Payload: json.RawMessage(`{}`)}
	if got, err := activateNativeHumanGaia(&s, command, r); err != nil || got != 18 {
		t.Fatalf("countdown=%d err=%v", got, err)
	}
	if _, err := activateNativeHumanGaia(&s, command, r); err == nil {
		t.Fatal("repeat activation admitted")
	}
	if got := nationForID(&s, "nation-normal").NativeEconomy.Gaia.CompletedTurn; got != 18 || s.Terminal.Ended {
		t.Fatalf("incorrect activation state: %d %+v", got, s.Terminal)
	}
}

func TestHumanGaiaActivationRejectsUnsupportedActorAndPayload(t *testing.T) {
	s, r := nativeHumanGaiaFixture(t)
	for _, command := range []Command{
		{Type: CommandActivateGaia, ActorPlayerID: "robot", Payload: json.RawMessage(`{}`)},
		{Type: CommandActivateGaia, ActorPlayerID: "normal", Payload: json.RawMessage(`{"completed_turn":1}`)},
		{Type: CommandActivateGaia, ActorPlayerID: "normal", Payload: json.RawMessage(`null`)},
	} {
		if _, err := activateNativeHumanGaia(&s, command, r); err == nil {
			t.Fatalf("invalid activation admitted: %+v", command)
		}
	}
}

func nativeHumanGaiaFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := nativeSourceYearFixture(t, "", func(rt *rules.RuntimeRules) {
		var err error
		rt.NativeWorldUnion, err = rules.CompileNativeWorldUnion([]byte(`ENDGAME_PROCESSING_TOWER {
TerrainImprovement TILEIMP_TOWER
MinNeeded 1
TurnsToActivate 5
}
ENDGAME_GAIA_COMPUTER { MinNeeded 1 }
ENDGAME_POWER_SATELLITE { MinNeeded 1 }`))
		if err != nil {
			t.Fatal(err)
		}
		rt.TerrainImprovements = append(rt.TerrainImprovements, rules.RuntimeTerrainImprovementDefinition{ID: "TILEIMP_TOWER"})
	})
	s.Phase.Mode = turns.ModeSequential
	for i, id := range s.Phase.ActivePlayerOrder {
		if id == "normal" {
			s.Phase.ActivePlayerIndex = i
		}
	}
	s.NativeSourceTurn.Events.SelectedActor = "normal"
	s.NativeSourceTurn.Events.Queue = nil
	n := nationForID(&s, "nation-normal")
	round := int32(13)
	n.NativeParticipant.SourceRound = &round
	n.NativeEconomy.Gaia = &NativeGaiaControllerState{Version: NativeGaiaControllerStateVersion, CompletedTurn: -1, Towers: 1, Mainframes: 1, Satellites: 1, Coverage: 1}
	return s, r
}
