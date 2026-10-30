package engine

import (
	"bytes"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeEconomyUnprotectedStarvationFailsClosedUntilSignedDebtCallbacksExist(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Food = 0
		}
	}
	raw, hash, _ := rules.CanonicalRuntimeDefinitions(*runtime)
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	before, _ := CanonicalStateJSON(state)
	_, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "starve", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
	// Source subtracts10000 BEFORE adding a negative growth rate, then adds10000
	// after one KillPop event. Its retained accumulator may therefore be negative.
	// Do not substitute legacy starvation or a positive borrowed-food accumulator.
	if err == nil || !strings.Contains(err.Error(), "native unprotected starvation") {
		t.Fatalf("uncertified signed source debt silently advanced: %v", err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("unsupported starvation modified original state/RNG")
	}
}
