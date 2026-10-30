package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeIdentityFixture(t *testing.T) (State, *rules.OriginalAIProgram) {
	t.Helper()
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: map[string][]byte{
		"UnitBuildLists.txt": []byte(`UNITS {}`), "BuildingBuildLists.txt": []byte(`BUILDINGS {}`), "WonderBuildLists.txt": []byte(`WONDERS {}`), "AdvanceLists.txt": []byte(`ADVANCES {}`), "ImprovementLists.txt": []byte(`IMPROVEMENTS {}`), "BuildListSequences.txt": []byte(`SEQUENCE {}`), "Goals.txt": []byte(`GOAL {}`), "strategies.txt": []byte(`STRATEGY {}`), "personalities.txt": []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`), "diplomacyproposal.txt": []byte(`PROPOSAL {}`), "diplomacythreat.txt": []byte(`THREAT {}`), "diplomacy.txt": []byte(`DIPLOMACY {}`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	runtime.NativePersonalities = &rules.RuntimeNativePersonalities{Version: rules.NativeCivilizationPersonalitiesVersion, CatalogHash: program.ContentHash(), SourceHash: strings.Repeat("a", 64), Civilizations: []rules.NativeCivilizationPersonalities{{ID: "BARBARIAN", Male: "MALE", Female: "FEMALE"}, {ID: "CIV", Male: "MALE", Female: "FEMALE"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := ordinaryBodyFixture()
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	state.Cities = nil
	state.Units = nil
	state.Nations[0].CivilizationID = "CIV"
	state.Nations[1].CivilizationID = "CIV"
	for n := range state.Players {
		slot := n + 1
		state.Players[n].NativeIndex = &slot
	}
	return state, program
}

func TestNativeIdentityActualFreshGenderAllParticipantsAndRestart(t *testing.T) {
	state, program := nativeIdentityFixture(t)
	before, _ := CanonicalStateJSON(state)
	if bytes.Contains(before, []byte("native_identity")) {
		t.Fatal("legacy identity defaulted")
	}
	for n, gender := range []string{rules.NativeGenderFemale, rules.NativeGenderMale} {
		actor := state.Players[n].ID
		if err := InitializeNativePlayerIdentity(&state, actor, gender, program); err != nil {
			t.Fatal(err)
		}
		identity, err := OwnNativePlayerIdentity(state, actor)
		expected := "FEMALE"
		if gender == rules.NativeGenderMale {
			expected = "MALE"
		}
		if err != nil || identity == nil || identity.PersonalityID != expected || identity.PlayerID != actor || identity.NativeIndex != n+1 || identity.CreatedTurn != state.Phase.Turn {
			t.Fatalf("actual assignment %+v err=%v", identity, err)
		}
		original, err := NativePlayerIdentityHash(*identity)
		if err != nil || len(original) != 64 {
			t.Fatal("identity binding", err)
		}
		identity.PersonalityID = "tampered"
		again, _ := OwnNativePlayerIdentity(state, actor)
		if again.PersonalityID != expected {
			t.Fatal("getter aliases canonicalidentity")
		}
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Nations[0].NativeIdentity.PersonalityID != "MALE" || restored.Nations[1].NativeIdentity.PersonalityID != "FEMALE" {
		t.Fatal("gender/source assignment lost on restart")
	}
	if err := InitializeNativePlayerIdentity(&restored, state.Players[0].ID, rules.NativeGenderMale, program); err == nil {
		t.Fatal("reassigned actual identity")
	}
}

func TestNativeIdentityNoOldSaveBackfillMissingGenderOrForeignProgram(t *testing.T) {
	for _, kind := range []string{"late", "gender", "program", "native-slot", "catalog"} {
		t.Run(kind, func(t *testing.T) {
			state, program := nativeIdentityFixture(t)
			gender := rules.NativeGenderFemale
			switch kind {
			case "late":
				state.Revision = 1
			case "gender":
				gender = ""
			case "program":
				program = nil
			case "native-slot":
				player, _ := playerByID(&state, "player-a")
				player.NativeIndex = nil
			case "catalog":
				state.AIControl.CatalogHash = strings.Repeat("b", 64)
			}
			if err := InitializeNativePlayerIdentity(&state, "player-a", gender, program); err == nil {
				t.Fatal("invented identity", kind)
			}
			if state.Nations[0].NativeIdentity != nil {
				t.Fatal("rejected constructor mutated nativeidentity")
			}
		})
	}
}

func TestNativeIdentityClosedWireRejectsReboundOrMissingFields(t *testing.T) {
	state, p := nativeIdentityFixture(t)
	if err := InitializeNativePlayerIdentity(&state, "player-a", rules.NativeGenderMale, p); err != nil {
		t.Fatal(err)
	}
	identity := state.Nations[0].NativeIdentity
	raw, _ := json.Marshal(identity)
	for _, change := range []struct{ old, new string }{{`"gender":"male"`, `"gender":null`}, {`"native_index":2`, `"native_index":2,"native_index":1`}, {`"personality_id":"MALE"`, `"personality_id":"FEMALE"`}, {`"created_turn":1`, `"unknown":1`}} {
		changed := bytes.Replace(raw, []byte(change.old), []byte(change.new), 1)
		var candidate NativePlayerIdentity
		err := json.Unmarshal(changed, &candidate)
		if err == nil {
			state.Nations[0].NativeIdentity = &candidate
			err = ValidateState(state)
		}
		if err == nil {
			t.Fatal("bad/rebound native identity accepted", string(changed))
		}
	}
}
