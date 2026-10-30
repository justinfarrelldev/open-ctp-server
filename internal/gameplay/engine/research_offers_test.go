package engine

import (
	"bytes"
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeResearchOfferFixture(t *testing.T) State {
	t.Helper()
	state, _ := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
		s.Cities = nil
		s.Units = nil
		r.RandomPolicy = ctp2rng.Version
		r.Movement = rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 1, Domains: []string{DomainLand}}, {ID: TerrainForest, Cost: 1, Domains: []string{DomainLand}}}}
		minimum := 3
		r.Constants.AdvanceChoicesMin = &minimum
		r.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 3}
		r.Advances = []rules.RuntimeAdvanceDefinition{{ID: "Z", SourceIndex: 1, Cost: 5}, {ID: "A", SourceIndex: 2, Cost: 5}, {ID: "F", SourceIndex: 3, Cost: 5}, {ID: "H", SourceIndex: 4, Cost: 5}, {ID: "C", SourceIndex: 5, Cost: 5}, {ID: "D", SourceIndex: 6, Cost: 5}}
	})
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	return state
}
func TestNativeResearchOffersFreshActualSharedRNGCacheAndCanonicalRestart(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	none := ""
	next, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	cache := nationForID(&next, "nation-a").ResearchOffers
	if cache == nil || cache.ResetCount != 1 || cache.LastAdvanceID == nil || *cache.LastAdvanceID != "" || len(cache.Ages) != 6 || len(cache.Offered) != 6 || next.RetailRNG.Calls != state.RetailRNG.Calls+3 {
		t.Fatal("native cache/global RNG initialization not actual", cache, next.RetailRNG.Calls)
	}
	offered := 0
	first := ""
	runtime, _ := rules.CompileRuntime(next.Rules.Definitions, next.Rules.ContentHash)
	order, _ := rules.OriginalResearchAdvanceOrder(runtime)
	for i, bit := range cache.Offered {
		if bit {
			offered++
			if cache.Ages[i] != 0 {
				t.Fatal("offered retained age not reset")
			}
			if first == "" {
				first = order[i].ID
			}
		}
	}
	if offered != 3 || nationForID(&next, "nation-a").ResearchTargetID != first || nationForID(&next, "nation-b").ResearchOffers != nil {
		t.Fatal("own first source-ordinal research/cache or foreign cache fabricated")
	}
	inputAfter, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, inputAfter) {
		t.Fatal("new-game initialization mutated caller state/RNG")
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := InitializePlayerResearchOffers(context.Background(), restored, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	repeated, _ := CanonicalStateJSON(repeat)
	if !bytes.Equal(raw, repeated) {
		t.Fatal("restart rerolled/reset existing source offer cache")
	}
	// It is shared nation mechanics, not an AI-only resource or private work.
	restored.Players[0].Controller = ControllerAI
	ai, err := InitializePlayerResearchOffers(context.Background(), restored, "player-b", &none)
	if err != nil {
		t.Fatal(err)
	}
	if nationForID(&ai, "nation-b").ResearchOffers == nil || ai.RetailRNG.Calls != next.RetailRNG.Calls+3 || len(ai.Notifications) != 0 || ai.Revision != state.Revision || ai.EventSequence != state.EventSequence {
		t.Fatal("human/AI cache initialization generated resources/events or skipped global RNG")
	}
}
func TestNativeResearchOffersFreshBaselineCannotGuessLastAdvanceOrMigrateOldProgress(t *testing.T) {
	none := ""
	for _, kind := range []string{"unknown-last", "unowned-last", "revision", "event", "turn", "earned-progress", "goal", "city", "rng"} {
		t.Run(kind, func(t *testing.T) {
			state := nativeResearchOfferFixture(t)
			last := &none
			switch kind {
			case "unknown-last":
				last = nil
			case "unowned-last":
				id := "Z"
				last = &id
			case "revision":
				state.Revision = 1
			case "event":
				state.EventSequence = 1
			case "turn":
				state.Phase.Turn = 2
			case "earned-progress":
				state.Nations[0].ResearchProgress = 1
			case "goal":
				state.Nations[0].ResearchGoalID = "Z"
			case "city":
				state.Cities = []City{{ID: "late", OwnerID: "player-a", TileID: "a", Population: 1}}
			case "rng":
				state.RetailRNG = nil
			}
			before, _ := CanonicalStateJSON(state)
			if _, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", last); err == nil {
				t.Fatal("missing native history/old game silently initialized")
			}
			after, _ := CanonicalStateJSON(state)
			if !bytes.Equal(before, after) {
				t.Fatal("failed initialization mutated state/RNG")
			}
		})
	}
}
func TestNativeResearchOfferCacheAdmissionAndOwnedClone(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	none := ""
	state, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"version", "ages", "bits", "age-range", "count", "last", "unowned-last", "empty-after-reset", "owned-bit"} {
		t.Run(kind, func(t *testing.T) {
			changed, err := canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			cache := nationForID(&changed, "nation-a").ResearchOffers
			switch kind {
			case "version":
				cache.Version = "future"
			case "ages":
				cache.Ages = nil
			case "bits":
				cache.Offered = nil
			case "age-range":
				cache.Ages[0] = 1001
			case "count":
				cache.ResetCount = 0
			case "last":
				cache.LastAdvanceID = nil
			case "empty-after-reset":
				cache.ResetCount = 2
			case "unowned-last":
				id := "Z"
				cache.LastAdvanceID = &id
			case "owned-bit":
				for i, bit := range cache.Offered {
					if bit {
						r, _ := rules.CompileRuntime(changed.Rules.Definitions, changed.Rules.ContentHash)
						order, _ := rules.OriginalResearchAdvanceOrder(r)
						nationForID(&changed, "nation-a").Advances = []string{order[i].ID}
						break
					}
				}
			}
			if err := ValidateState(changed); err == nil {
				t.Fatal("malformed/unbound source offer cache admitted", kind)
			}
		})
	}
	clone := cloneStateForNormalization(state)
	nationForID(&clone, "nation-a").ResearchOffers.Ages[0] = 999
	if nationForID(&state, "nation-a").ResearchOffers.Ages[0] == 999 {
		t.Fatal("normalization clone aliased native age authority")
	}
}
