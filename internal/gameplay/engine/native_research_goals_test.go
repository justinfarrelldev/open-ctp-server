package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeResearchGoalFixture(t *testing.T) State {
	t.Helper()
	state := nativeResearchOfferFixture(t)
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	minimum := 6
	r.Constants.AdvanceChoicesMin = &minimum
	r.ResearchOffers.MinimumChoices = minimum
	r.Advances = []rules.RuntimeAdvanceDefinition{{ID: "Z", SourceIndex: 1, Cost: 5}, {ID: "A", SourceIndex: 2, Cost: 5}, {ID: "LEFT", SourceIndex: 3, Cost: 5, Prerequisites: []string{"Z"}}, {ID: "RIGHT", SourceIndex: 4, Cost: 5, Prerequisites: []string{"A"}}, {ID: "GOAL", SourceIndex: 5, Cost: 5, Prerequisites: []string{"LEFT", "RIGHT"}}, {ID: "DIRECT", SourceIndex: 6, Cost: 5, Prerequisites: []string{"Z", "A"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	none := ""
	state, err = InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func TestNativeResearchGoalUsesFirstOfferedPrerequisiteElseLastUnmetChain(t *testing.T) {
	state := nativeResearchGoalFixture(t)
	r, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	owner := nationForID(&state, "nation-a")
	// Neither LEFT nor RIGHT is directly offered. Source follows LAST unmet
	// RIGHT then its offered A; ordinary full-graph DFS would choose Z instead.
	next, err := researchGoalNext(*owner, r, "GOAL")
	if err != nil || next != "A" {
		t.Fatal("source goal last-unmet chain replaced by sorted/full-tree traversal", next, err)
	}
	next, err = researchGoalNext(*owner, r, "DIRECT")
	if err != nil || next != "Z" {
		t.Fatal("source first directly offered prerequisite ignored DB field order", next, err)
	}
	raw := json.RawMessage(`{"advance_id":"DIRECT"}`)
	accepted, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-goal", ActorPlayerID: "player-a", Type: CommandSetResearchGoal, Payload: raw}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if got := nationForID(&accepted, "nation-a"); got.ResearchGoalID != "DIRECT" || got.ResearchTargetID != "Z" {
		t.Fatal("ordinary native goal route disagrees with source observation", got)
	}
	saved, _ := CanonicalStateJSON(accepted)
	if _, err := DecodeCanonicalStateJSON(saved); err != nil {
		t.Fatal(err)
	}
	// The same graph still uses the pre-existing deterministic legacy policy.
	owner.ResearchOffers = nil
	r.ResearchOffers = nil
	legacy, err := researchGoalNext(*owner, r, "GOAL")
	if err != nil || legacy != "Z" {
		t.Fatal("native policy migrated legacy graph traversal", legacy, err)
	}
}
func TestNativeResearchGoalNoOfferedRoutePreservesValidCurrentWorkAndGoal(t *testing.T) {
	state := nativeResearchGoalZOnlyFixture(t)
	owner := nationForID(&state, "nation-a")
	owner.ResearchProgress = 2
	// A prerequisite may be known but NOT currently offered. No new offer mask
	// can be inferred from its known prerequisites or a different route's leaf.
	if !CanSetResearchGoal(*owner, mustNativeGoalRules(t, state), "GOAL") {
		t.Fatal("source valid goal with no offered chain was fabricated unavailable")
	}
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "pending-native-goal", ActorPlayerID: "player-a", Type: CommandSetResearchGoal, Payload: json.RawMessage(`{"advance_id":"GOAL"}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	got := nationForID(&next, "nation-a")
	if got.ResearchGoalID != "GOAL" || got.ResearchTargetID != owner.ResearchTargetID || got.ResearchProgress != 2 {
		t.Fatal("pending native goal erased valid current work/visited another branch", got)
	}
}
func nativeResearchGoalZOnlyFixture(t *testing.T) State {
	t.Helper()
	state := nativeResearchGoalFixture(t)
	r := mustNativeGoalRules(t, state)
	minimum := 1
	r.Constants.AdvanceChoicesMin = &minimum
	r.ResearchOffers.MinimumChoices = minimum
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	owner := nationForID(&state, "nation-a")
	owner.ResearchOffers = nil
	owner.ResearchTargetID = ""
	none := ""
	found := false
	// Prior-draw search only establishes an ordinary source-offering fixture.
	// Production selectors cannot replace/reroll their canonical stream.
	for seed := int32(0); seed < 100; seed++ {
		trial := state
		rng := ctp2rng.New(123)
		for draw := int32(0); draw < seed; draw++ {
			rng.Next(1)
		} // fixture prior ordinary startup draws
		trial.RetailRNG = &rng
		initialized, err := InitializePlayerResearchOffers(context.Background(), trial, "player-a", &none)
		if err != nil {
			t.Fatal(err)
		}
		if nationForID(&initialized, "nation-a").ResearchTargetID == "Z" {
			state = initialized
			found = true
			break
		}
	}
	if !found {
		t.Fatal("fixture prior-draw count for source Z offer missing")
	}
	return state
}
func TestNativeResearchGoalCompletionWithNoOfferedRouteDoesNotRetainOwnedTargetOrInventFallback(t *testing.T) {
	state := nativeResearchGoalZOnlyFixture(t)
	r := mustNativeGoalRules(t, state)
	accepted, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-pending-chain", ActorPlayerID: "player-a", Type: CommandSetResearchGoal, Payload: json.RawMessage(`{"advance_id":"DIRECT"}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	nationForID(&accepted, "nation-a").ResearchProgress = 4
	next, _, _, err := Apply(accepted, Command{SchemaVersion: CommandSchemaV1, ID: "native-finish-pending-chain", ActorPlayerID: "player-a", Type: CommandRoundComplete}, accepted.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	got := nationForID(&next, "nation-a")
	if !containsString(got.Advances, "Z") || !nativeResearchOffered(*got, r, "LEFT") || nativeResearchOffered(*got, r, "A") || got.ResearchGoalID != "DIRECT" || got.ResearchTargetID != "" || got.ResearchProgress != 0 {
		t.Fatal("unsafe owned-target retention or invented unrelated fallback after source no-route", got)
	}
	saved, _ := CanonicalStateJSON(next)
	if _, err := DecodeCanonicalStateJSON(saved); err != nil {
		t.Fatal(err)
	}
}

func mustNativeGoalRules(t *testing.T, state State) rules.RuntimeRules {
	t.Helper()
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestNativeResearchGoalCycleSafetyDoesNotEvaluateUnusedBranches(t *testing.T) {
	state := nativeResearchGoalFixture(t)
	r := mustNativeGoalRules(t, state)
	owner := nationForID(&state, "nation-a")
	for i := range r.Advances {
		if r.Advances[i].ID == "RIGHT" {
			r.Advances[i].Prerequisites = []string{"GOAL"}
		}
	}
	if _, err := researchGoalNext(*owner, r, "GOAL"); err == nil {
		t.Fatal("source last-unmet recursion cycle was not excluded")
	}
	// Root has an immediate offered Z, so the unused cyclic graph is not read.
	for i := range r.Advances {
		if r.Advances[i].ID == "GOAL" {
			r.Advances[i].Prerequisites = []string{"RIGHT", "Z"}
		}
	}
	if next, err := researchGoalNext(*owner, r, "GOAL"); err != nil || next != "Z" {
		t.Fatal("unread cycle suppressed an independently known immediate native choice", next, err)
	}
}
