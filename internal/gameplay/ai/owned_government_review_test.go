package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedGovernmentKnownFirstChoiceIgnoresUnknownLaterEligibility(t *testing.T) {
	state, policy := ownedGovernmentFixture(t)
	in := ownedRallyPassInput(t, state)
	for n := range in.Projection.Rules.Governments {
		if in.Projection.Rules.Governments[n].ID == "TIE" {
			in.Projection.Rules.Governments[n].Eligibility = nil
		}
	}
	step, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil || !step.Known || step.GovernmentID != "FIRST" || step.Command == nil {
		t.Fatal("unread later native getter suppressed independently known first preference", err)
	}
}
func TestOwnedGovernmentForeignNoninterferenceThresholdAndOwnedPolicySlices(t *testing.T) {
	state, policy := ownedGovernmentFixture(t)
	in := ownedRallyPassInput(t, state)
	before, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(before)
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "FOREIGN_CITY_CANARY", OwnerID: "enemy", Stale: true, Population: 999, Queue: []engine.ProductionItem{{ID: "FOREIGN_QUEUE"}}})
	in.Projection.Units = append(in.Projection.Units, visibility.UnitProjection{ID: "FOREIGN_UNIT_CANARY", OwnerID: "enemy", TypeID: "hidden", Health: 999})
	changed, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(changed)
	if !bytes.Equal(raw, encoded) || bytes.Contains(encoded, []byte("CANARY")) {
		t.Fatal("foreign city/unit facts affected source OWN government choice")
	}
	copy := policy.Order()
	copy[0] = "FIRST"
	if policy.Order()[0] != "LOCKED" {
		t.Fatal("policy exposed mutable source order")
	}
	// Source threshold equality1 passes; one further real OWN city makes both
	// preferred threshold1 governments unsuitable, without record0 fallback.
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "extra-own", OwnerID: in.Projection.ViewerPlayerID, TileID: "extra", Observed: in.Projection.Turn})
	none, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil || !none.Known || none.Command != nil || none.GovernmentID != "" {
		t.Fatal("source city count threshold bypassed or no-choice defaulted", err)
	}
}

func TestOwnedGovernmentUnconditionalPreferenceNeedsNoAdvanceRoster(t *testing.T) {
	state, policy := ownedGovernmentFixture(t)
	in := ownedRallyPassInput(t, state)
	policy.order = []string{"FIRST"}
	in.Projection.Research = nil
	d, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil || d.Command == nil || d.Command.TargetID != "FIRST" {
		t.Fatal(d, err)
	}
}
