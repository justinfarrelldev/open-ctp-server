package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativePlayerIndexZeroIsActualNeutralIdentityNotPaletteOrFirstAccount(t *testing.T) {
	state := nativePlayerIndexFixture(t)
	state.Barbarians = &BarbarianState{PlayerID: "barbarian"}
	state.Players = append(state.Players, Player{ID: "barbarian", NationID: "barbarian", Lifecycle: PlayerActive, Controller: ControllerAI})
	state.Nations = append(state.Nations, Nation{ID: "barbarian"})
	next, err := InitializeNativePlayerIndices(state, []string{"player-b", "player-a"})
	if err != nil {
		t.Fatal(err)
	}
	neutral, _ := playerByIDValue(next, "barbarian")
	if neutral.NativeIndex == nil || *neutral.NativeIndex != 0 {
		t.Fatal("actual neutral faction did not retain native player0")
	}
	copy, err := canonicalClone(next)
	if err != nil {
		t.Fatal(err)
	}
	player, _ := playerByID(&copy, "barbarian")
	*player.NativeIndex = 3
	if err := ValidateState(copy); err == nil {
		t.Fatal("neutral identity accepted ordinary political slot")
	}
}
func TestLatentBarbarianPolicyBirthGetsActualReservedNativeSlotWithoutReindexingEmpires(t *testing.T) {
	state := nativePlayerIndexFixture(t)
	runtime := mustNativeGoalRules(t, state)
	state, err := InitializeBarbarianPolicy(state, &runtime, "barbarian", nil)
	if err != nil {
		t.Fatal(err)
	}
	state, err = InitializeNativePlayerIndices(state, []string{"player-b", "player-a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := playerByIDValue(state, "barbarian"); exists {
		t.Fatal("fixture's neutral template unexpectedly created an active source actor")
	}
	if err := ensureBarbarianActor(&state, &runtime); err != nil {
		t.Fatal(err)
	}
	neutral, known := playerByIDValue(state, "barbarian")
	a, _ := playerByIDValue(state, "player-a")
	b, _ := playerByIDValue(state, "player-b")
	if !known || neutral.NativeIndex == nil || *neutral.NativeIndex != 0 || *a.NativeIndex != 2 || *b.NativeIndex != 1 {
		t.Fatal("actual latent neutral birth omitted reserved0 or reindexed empires", neutral, a, b)
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
}

func TestNativePlayerSourceCapacityAndFutureVersionRejectSafely(t *testing.T) {
	state := nativePlayerIndexFixture(t)
	state.Players = nil
	state.Nations = nil
	state.Phase.ActivePlayerOrder = nil
	order := []string{}
	for i := 0; i < rules.OriginalMaxPlayers; i++ {
		id := fmt.Sprint("p", i)
		state.Players = append(state.Players, Player{ID: id, NationID: id, Lifecycle: PlayerActive, Controller: ControllerHuman})
		state.Nations = append(state.Nations, Nation{ID: id})
		state.Phase.ActivePlayerOrder = append(state.Phase.ActivePlayerOrder, id)
		order = append(order, id)
	}
	if _, err := InitializeNativePlayerIndices(state, order); err == nil {
		t.Fatal("source political array capacity exceeded instead of fail-closed")
	}
	r := mustNativeGoalRules(t, state)
	r.PlayerIndexVersion = "future"
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err == nil {
		_, err = rules.CompileRuntime(raw, hash)
	}
	if err == nil {
		t.Fatal("unsupported player-index pin version admitted")
	}
}
