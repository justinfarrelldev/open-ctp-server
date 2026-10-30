package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchCommandsSharedOfferedPermissionAndRetargetPreservesScienceAndGoal(t *testing.T) {
	for _, ai := range []bool{false, true} {
		t.Run(map[bool]string{false: "human", true: "AI"}[ai], func(t *testing.T) {
			state := nativeResearchGoalZOnlyFixture(t)
			r := mustNativeGoalRules(t, state)
			r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
			raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules.Definitions = raw
			state.Rules.ContentHash = hash
			if ai {
				for i := range state.Players {
					if state.Players[i].ID == "player-a" {
						state.Players[i].Controller = ControllerAI
					}
				}
			}
			owner := nationForID(&state, "nation-a")
			owner.ResearchProgress = 2
			owner.ResearchGoalID = "DIRECT"
			calls := state.RetailRNG.Calls
			if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "unoffered-change", ActorPlayerID: "player-a", Type: CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"A"}`)}, state.Rules, fixtureSources()); err == nil {
				t.Fatal("controller type bypassed actual native offered mask")
			}
			// The offered Z selection preserves the ordinary science pool and pending
			// goal, as both Player::SetResearching and Advances::SetResearching do.
			next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "offered-change", ActorPlayerID: "player-a", Type: CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"Z"}`)}, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			got := nationForID(&next, "nation-a")
			if got.ResearchProgress != 2 || got.ResearchGoalID != "DIRECT" || got.ResearchTargetID != "Z" || next.RetailRNG.Calls != calls {
				t.Fatal("native retarget reset science/goal or drew RNG", got)
			}
			// A DIFFERENT actually offered manual target keeps the same pool/goal.
			all := nativeResearchGoalFixture(t)
			rr := mustNativeGoalRules(t, all)
			rr.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
			defs, pin, err := rules.CanonicalRuntimeDefinitions(rr)
			if err != nil {
				t.Fatal(err)
			}
			all.Rules.Definitions = defs
			all.Rules.ContentHash = pin
			nationForID(&all, "nation-a").ResearchProgress = 3
			nationForID(&all, "nation-a").ResearchGoalID = "DIRECT"
			retarget, _, _, err := Apply(all, Command{SchemaVersion: CommandSchemaV1, ID: "actual-retarget", ActorPlayerID: "player-a", Type: CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"A"}`)}, all.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if got := nationForID(&retarget, "nation-a"); got.ResearchTargetID != "A" || got.ResearchProgress != 3 || got.ResearchGoalID != "DIRECT" {
				t.Fatal("different native retarget lost shared science/goal", got)
			}
			// Native goal routing through a different offered leaf also preserves pool.
			r.Constants.AdvanceChoicesMin = func() *int { x := 6; return &x }()
			r.ResearchOffers.MinimumChoices = 6
			raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
			if err != nil {
				t.Fatal(err)
			}
			fresh := nativeResearchGoalFixture(t)
			fresh.Rules.Definitions = raw
			fresh.Rules.ContentHash = hash
			leaf := nationForID(&fresh, "nation-a")
			leaf.ResearchProgress = 3
			changed, _, _, err := Apply(fresh, Command{SchemaVersion: CommandSchemaV1, ID: "native-goal-change", ActorPlayerID: "player-a", Type: CommandSetResearchGoal, Payload: json.RawMessage(`{"advance_id":"GOAL"}`)}, fresh.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if got := nationForID(&changed, "nation-a"); got.ResearchTargetID != "A" || got.ResearchProgress != 3 {
				t.Fatal("native source goal selection erased accumulated science", got)
			}
		})
	}
}
func TestNativeResearchCommandOmissionPreservesPreviousManualSemantics(t *testing.T) {
	state := nativeResearchGoalFixture(t)
	owner := nationForID(&state, "nation-a")
	owner.ResearchProgress = 3
	owner.ResearchGoalID = "DIRECT"
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "old-retarget", ActorPlayerID: "player-a", Type: CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"A"}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	got := nationForID(&next, "nation-a")
	if got.ResearchTargetID != "A" || got.ResearchProgress != 0 || got.ResearchGoalID != "" {
		t.Fatal("new research command semantics silently migrated prior cache-only pin", got)
	}
}

func TestNativeResearchCommandsCannotActivateWithoutOfferedCacheOrRequiredPolicy(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	r := mustNativeGoalRules(t, state)
	r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	if CanResearchAdvance(*nationForID(&state, "nation-a"), r, "Z") {
		t.Fatal("missing native cache became fresh prerequisite permission")
	}
	none := ""
	state, err = InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	r.ResearchOffers = nil
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err == nil {
		_, err = rules.CompileRuntime(raw, hash)
	}
	if err == nil {
		t.Fatal("native command profile admitted without offer-state policy")
	}
	r = mustNativeGoalRules(t, state)
	r.ResearchCommandsVersion = "future"
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err == nil {
		_, err = rules.CompileRuntime(raw, hash)
	}
	if err == nil {
		t.Fatal("unsupported research command version admitted")
	}
}
