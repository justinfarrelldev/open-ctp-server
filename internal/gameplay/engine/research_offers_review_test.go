package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchCacheClosedJSONDoesNotDefaultMissingFacts(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"version":"ctp2-source-research-offer-cache-v1","ages":[0],"offered":[true],"reset_count":1,"last_advance_id":""}`,
		`{"version":"ctp2-source-research-offer-cache-v1","ages":[null],"offered":[true],"just_enabled":0,"reset_count":1,"last_advance_id":""}`,
		`{"version":"ctp2-source-research-offer-cache-v1","ages":[0],"offered":[null],"just_enabled":0,"reset_count":1,"last_advance_id":""}`,
		`{"version":"ctp2-source-research-offer-cache-v1","ages":[0],"offered":[true],"just_enabled":0,"reset_count":1,"last_advance_id":null}`,
		`{"version":"ctp2-source-research-offer-cache-v1","ages":[0],"offered":[true],"just_enabled":0,"reset_count":1,"reset_count":2,"last_advance_id":""}`,
		`{"version":"ctp2-source-research-offer-cache-v1","ages":[0],"offered":[true],"just_enabled":0,"reset_count":1,"last_advance_id":"","future":0}`,
	} {
		var cache NativeResearchOfferCache
		if err := json.Unmarshal([]byte(raw), &cache); err == nil {
			t.Fatal("unknown/null/missing/duplicate native history silently defaulted", raw)
		}
	}
}
func TestNativeResearchSharedAgeGateIsSourceNetworkOnlyWithoutLegacyMigration(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.Ages = []rules.RuntimeAgeDefinition{{ID: "EARLY", Index: 0}, {ID: "LATE", Index: 1}}
	r.StartAgeID = "EARLY"
	r.EndAgeID = "EARLY"
	for i := range r.Advances {
		r.Advances[i].AgeID = "LATE"
	}
	owner := nationForID(&state, "nation-a")
	r.NetworkGame = false
	if !CanResearchAdvance(*owner, r, "Z") {
		t.Fatal("native single-player default-mod policy invented network ending-age exclusion")
	}
	r.NetworkGame = true
	if CanResearchAdvance(*owner, r, "Z") {
		t.Fatal("native network ending-age gate omitted")
	}
	r.ResearchOffers = nil
	r.NetworkGame = false
	if CanResearchAdvance(*owner, r, "Z") {
		t.Fatal("legacy ending-age semantics silently migrated")
	}
}

func TestNativeResearchCacheNetworkGateAndExplicitKnownLastAcquisition(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.NetworkGame = true
	r.StartAgeID = "EARLY"
	r.EndAgeID = "EARLY"
	r.Ages = []rules.RuntimeAgeDefinition{{ID: "EARLY", Index: 0}, {ID: "LATE", Index: 1}}
	for i := range r.Advances {
		r.Advances[i].AgeID = "LATE"
		if r.Advances[i].ID == "Z" {
			r.Advances[i].AgeID = "EARLY"
		}
		if r.Advances[i].ID == "A" {
			r.Advances[i].AgeID = "EARLY"
			r.Advances[i].Prerequisites = []string{"Z"}
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	nationForID(&state, "nation-a").Advances = []string{"Z"}
	last := "Z"
	calls := state.RetailRNG.Calls
	next, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &last)
	if err != nil {
		t.Fatal(err)
	}
	owner := nationForID(&next, "nation-a")
	if owner.ResearchTargetID != "A" || owner.ResearchOffers.JustEnabled != 1 || next.RetailRNG.Calls != calls {
		t.Fatal("network end-age/default-mod/newly-enabled actual source producer", owner, next.RetailRNG.Calls, calls)
	}
	snapshot := SnapshotNativeResearchOffers(*owner)
	snapshot.Ages[0] = 999
	*snapshot.LastAdvanceID = "changed"
	if owner.ResearchOffers.Ages[0] == 999 || *owner.ResearchOffers.LastAdvanceID != "Z" {
		t.Fatal("native owned observation aliased canonical authority")
	}
}
