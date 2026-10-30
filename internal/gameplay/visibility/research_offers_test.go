package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchOffersProjectionIsActualOwnCacheNotPrerequisiteSubstitution(t *testing.T) {
	state := visibleWarHistoryState(t)
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.BaseRevision = 0
	state.Phase.Turn = 1
	state.Diplomacy = nil
	state.Policy.Wars = nil
	state.Cities = nil
	runtime, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	minimum := 1
	runtime.Constants.AdvanceChoicesMin = &minimum
	runtime.RandomPolicy = ctp2rng.Version
	runtime.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 1}
	runtime.Advances = []rules.RuntimeAdvanceDefinition{{ID: "Z", SourceIndex: 1, Cost: 5}, {ID: "A", SourceIndex: 2, Cost: 5}, {ID: "F", SourceIndex: 3, Cost: 5}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	none := ""
	state, err = engine.InitializePlayerResearchOffers(context.Background(), state, "a", &none)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.InitializePlayerResearchOffers(context.Background(), state, "b", &none)
	if err != nil {
		t.Fatal(err)
	}
	own, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if own.Research == nil || own.Research.NativeOffers == nil || len(own.Research.NativeOffers.Offered) != 3 || len(own.Research.Available) != 3 {
		t.Fatal("actual offered cache missing or ordinary manual/prerequisite options silently narrowed")
	}
	offered := 0
	for _, bit := range own.Research.NativeOffers.Offered {
		if bit {
			offered++
		}
	}
	if offered != 1 {
		t.Fatal("native CanResearch fabricated all prerequisite-eligible options")
	}
	before, _ := json.Marshal(own.Research.NativeOffers)
	own.Research.NativeOffers.Ages[0] = 999
	*own.Research.NativeOffers.LastAdvanceID = "changed"
	for n := range state.Nations {
		if state.Nations[n].ID == "b" {
			state.Nations[n].ResearchOffers.Ages[0] = 888
		}
	}
	after, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(after.Research.NativeOffers)
	if !bytes.Equal(before, encoded) || bytes.Contains(encoded, []byte("changed")) {
		t.Fatal("foreign cache or returned bytes changed actual owner facts")
	}
	// A foreign cache cannot create own known history in an old/unknown actor.
	for n := range state.Nations {
		if state.Nations[n].ID == "a" {
			state.Nations[n].ResearchOffers = nil
		}
	}
	absent, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if absent.Research.NativeOffers != nil {
		t.Fatal("foreign or prerequisite snapshot reconstructed absent own offer cache")
	}
}
