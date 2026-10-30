package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativePoliticalPlayerIdentityProjectsExplicitSourceSlotNotPaletteAndOwnsValues(t *testing.T) {
	state := visibleWarHistoryState(t)
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.BaseRevision = 0
	state.Phase.Turn = 1
	state.Diplomacy = nil
	state.Policy.Wars = nil
	runtime, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state, err = engine.InitializeNativePlayerIndices(state, []string{"c", "a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if p.Rules.PlayerIndexVersion != rules.OriginalPlayerIndexVersion {
		t.Fatal("viewer lost index pin provenance")
	}
	expected := map[string]int{"c": 1, "a": 2, "b": 3}
	for _, player := range p.Players {
		if player.NativeIndex == nil || *player.NativeIndex != expected[player.ID] {
			t.Fatal("canonical public ID ordering became political source index", player)
		}
		*player.NativeIndex = 9
	}
	again, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range again.Players {
		if *player.NativeIndex != expected[player.ID] {
			t.Fatal("returned public identity mutated canonical player index")
		}
	}
	for i := range state.Players {
		state.Players[i].NativeIndex = nil
	}
	unknown, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range unknown.Players {
		if player.NativeIndex != nil {
			t.Fatal("view reconstructed omitted source slot")
		}
	}
}
