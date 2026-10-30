package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeResearchGoalAliasFixture(t *testing.T) State {
	t.Helper()
	state := nativeResearchGoalZOnlyFixture(t)
	r := mustNativeGoalRules(t, state)
	r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	r.ResearchGoalAliasesVersion = rules.OriginalResearchGoalAliasesVersion
	r.Units[0].Prerequisites = []string{"DIRECT"}
	r.Production = append(r.Production, rules.RuntimeProduction{ID: "ALIAS_B", Kind: "building", Cost: 1, Prerequisites: []string{"DIRECT"}}, rules.RuntimeProduction{ID: "ALIAS_W", Kind: "wonder", Cost: 1, Prerequisites: []string{"DIRECT"}})
	r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "ALIAS_G", EnableAdvanceID: "DIRECT"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	owner := nationForID(&state, "nation-a")
	owner.ResearchProgress = 3
	owner.ResearchTargetID = "Z"
	return state
}
func TestNativeResearchObjectGoalSharedAliasesPreservePoolSourceRouteAndRestart(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, kind := range []string{"unit", "building", "wonder", "government", "advance"} {
			t.Run(controller+"/"+kind, func(t *testing.T) {
				state := nativeResearchGoalAliasFixture(t)
				r := mustNativeGoalRules(t, state)
				id := map[string]string{"unit": r.Units[0].ID, "building": "ALIAS_B", "wonder": "ALIAS_W", "government": "ALIAS_G", "advance": "DIRECT"}[kind]
				for i := range state.Players {
					if state.Players[i].ID == "player-a" {
						state.Players[i].Controller = controller
					}
				}
				payload, _ := json.Marshal(map[string]string{"database": kind, "record_id": id})
				calls := state.RetailRNG.Calls
				next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-db-goal", ActorPlayerID: "player-a", Type: CommandSetResearchObjectGoal, Payload: payload}, state.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
				got := nationForID(&next, "nation-a")
				if got.ResearchGoalID != "DIRECT" || got.ResearchTargetID != "Z" || got.ResearchProgress != 3 || next.RetailRNG.Calls != calls {
					t.Fatal("typed source alias did not route actual offered Z preserving pool/no RNG", got)
				}
				raw, _ := CanonicalStateJSON(next)
				loaded, err := DecodeCanonicalStateJSON(raw)
				if err != nil || nationForID(&loaded, "nation-a").ResearchGoalID != "DIRECT" {
					t.Fatal("source DB goal did not survive restart", err)
				}
			})
		}
	}
}
func TestAliasProfileDoesNotPermitDirectGoalToFallbackFromMissingNativeOffers(t *testing.T) {
	state := nativeResearchGoalAliasFixture(t)
	nationForID(&state, "nation-a").ResearchOffers = nil
	if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "uninitialized-direct-goal", ActorPlayerID: "player-a", Type: CommandSetResearchGoal, Payload: []byte(`{"advance_id":"DIRECT"}`)}, state.Rules, fixtureSources()); err == nil {
		t.Fatal("new alias profile direct goal fell back to fresh legacy eligibility without actual offered history")
	}
}
func TestNativeResearchObjectGoalRejectsMissingProfileCacheWrongKindAndExtraAuthority(t *testing.T) {
	for _, kind := range []string{"old-profile", "missing-cache", "wrong-kind", "unbound-advance", "unknown", "ignored-database", "extra-field", "null-field", "duplicate-field"} {
		t.Run(kind, func(t *testing.T) {
			state := nativeResearchGoalAliasFixture(t)
			payload := json.RawMessage(`{"database":"building","record_id":"ALIAS_B"}`)
			switch kind {
			case "old-profile":
				r := mustNativeGoalRules(t, state)
				r.ResearchGoalAliasesVersion = ""
				raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
				if err != nil {
					t.Fatal(err)
				}
				state.Rules.Definitions = raw
				state.Rules.ContentHash = hash
			case "missing-cache":
				nationForID(&state, "nation-a").ResearchOffers = nil
			case "wrong-kind":
				payload = []byte(`{"database":"wonder","record_id":"ALIAS_B"}`)
			case "unbound-advance":
				payload = []byte(`{"database":"advance","record_id":"foreign"}`)
			case "unknown":
				payload = []byte(`{"database":"unit","record_id":"missing"}`)
			case "ignored-database":
				payload = []byte(`{"database":"orders","record_id":"ALIAS_B"}`)
			case "extra-field":
				payload = []byte(`{"database":"building","record_id":"ALIAS_B","advance_id":"A"}`)
			case "null-field":
				payload = []byte(`{"database":null,"record_id":"ALIAS_B"}`)
			case "duplicate-field":
				payload = []byte(`{"database":"wonder","database":"building","record_id":"ALIAS_B"}`)
			}
			before, _ := CanonicalStateJSON(state)
			if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "invalid-alias", ActorPlayerID: "player-a", Type: CommandSetResearchObjectGoal, Payload: payload}, state.Rules, fixtureSources()); err == nil {
				t.Fatal("invalid alias/old pin/missing actual cache/extra actor authority accepted")
			}
			after, _ := CanonicalStateJSON(state)
			if string(before) != string(after) {
				t.Fatal("rejected alias mutated caller state")
			}
		})
	}
}
