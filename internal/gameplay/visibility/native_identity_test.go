package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeIdentityProjectionOwnOnlyAndLegacyOmitted(t *testing.T) {
	state := fixtureState()
	state.Cities = nil
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	catalog := strings.Repeat("a", 64)
	runtime.NativePersonalities = &rules.RuntimeNativePersonalities{Version: rules.NativeCivilizationPersonalitiesVersion, CatalogHash: catalog, SourceHash: strings.Repeat("b", 64), Civilizations: []rules.NativeCivilizationPersonalities{{ID: "CIV_A", Male: "MALE_A", Female: "FEMALE_A"}, {ID: "CIV_B", Male: "HIDDEN_NATIVE_PERSONALITY", Female: "OTHER_NATIVE_PERSONALITY"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: runtime.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 11, RulesHash: hash, CatalogHash: catalog}
	state.Nations = []engine.Nation{{ID: "a", CivilizationID: "CIV_A"}, {ID: "b", CivilizationID: "CIV_B"}}
	for n := range state.Players {
		slot := n + 1
		state.Players[n].NativeIndex = &slot
	}
	legacy, err := AIInput(state, "a")
	if err != nil || bytes.Contains(legacy, []byte("own_native_identity")) {
		t.Fatal("missing legacy native identity defaulted", err)
	}
	for n, personality := range []string{"MALE_A", "HIDDEN_NATIVE_PERSONALITY"} {
		p := state.Players[n]
		state.Nations[n].NativeIdentity = &engine.NativePlayerIdentity{Version: engine.NativePlayerIdentityVersion, GameID: 11, PlayerID: p.ID, NationID: p.NationID, NativeIndex: *p.NativeIndex, CreatedTurn: 1, CivilizationID: state.Nations[n].CivilizationID, Gender: rules.NativeGenderMale, PersonalityID: personality, RulesHash: hash, CatalogHash: catalog}
	}
	own, err := ProjectContext(context.Background(), state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if own.OwnNativeIdentity == nil || own.OwnNativeIdentity.PersonalityID != "MALE_A" {
		t.Fatal("missing actual own identity")
	}
	encoded, _ := json.Marshal(own)
	if bytes.Contains(encoded, []byte("HIDDEN_NATIVE_PERSONALITY")) {
		t.Fatal("foreign actual personality leaked")
	}
	own.OwnNativeIdentity.PersonalityID = "tampered"
	again, err := ProjectContext(context.Background(), state, "a")
	if err != nil || again.OwnNativeIdentity.PersonalityID != "MALE_A" {
		t.Fatal("projection aliases canonicalidentity", err)
	}
}

func TestAIInputContextSameProjectionAndCancellation(t *testing.T) {
	state := fixtureState()
	old, err := AIInput(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	current, err := AIInputContext(context.Background(), state, "a")
	if err != nil || !bytes.Equal(old, current) {
		t.Fatal("context wrapper changed ordinary projection", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if data, err := AIInputContext(ctx, state, "a"); !errors.Is(err, context.Canceled) || data != nil {
		t.Fatal("AI projection ignored canceled context", err)
	}
	if data, err := AIInputContext(nil, state, "a"); err == nil || data != nil {
		t.Fatal("nil AI projection context admitted")
	}
}
