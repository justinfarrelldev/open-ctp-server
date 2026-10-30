package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedPlayerBuildState(t *testing.T, options ...func(*rules.RuntimeRules)) (engine.State, *OriginalGovernorBuildPolicy) {
	t.Helper()
	state, policy := ownedGovernorBuildFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.UnitBuildPolicyVersion = rules.OriginalUnitBuildPolicyVersion
	for n := range runtime.Units {
		runtime.Units[n].Buildability = &rules.RuntimeUnitBuildability{CantBuild: runtime.Units[n].ID == "U1"}
	}
	for _, option := range options {
		option(&runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	return state, policy
}
func TestObservedGovernorDemandUsesActualPlayerBuildabilityNotCallerOrCityCatalogGuess(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedPlayerBuildState(t)
	in := ownedRallyPassInput(t, state)
	quote := in.Projection.UnitBuildability
	if quote == nil || quote.Schema != engine.PlayerUnitBuildabilityVersion {
		t.Fatal("actual owner projection lacks native player quote")
	}
	roster, err := ObserveOwnedGovernorInventory(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	resources := retail.GovernorDemandInput{TotalProduction: 100, CityLimit: 10}
	for _, unit := range in.Projection.Rules.Units {
		resources.Units = append(resources.Units, retail.GovernorUnit{ID: unit.ID, PlayerCanBuild: true, FreightPerUnit: 100})
	}
	// Incomplete city-specific catalog is not player eligibility, including a full
	// or busy queue. U1 is known denied by its actual raw DB CantBuild profile.
	for n := range in.Projection.Cities {
		in.Projection.Cities[n].ProductionOptions = nil
	}
	demand, known, err := AssessObservedGovernorDemand(ctx, in, policy, roster, resources)
	if err != nil || !known || demand.Roles[retail.RoleAir].BestID != "U0" || demand.CurrentCounts["U1"] != 1 {
		t.Fatalf("player flags guessed from caller/city catalog or existing unbuildable unit discarded: %+v/%v", demand, err)
	}
	in.Projection.UnitBuildability = nil
	if _, known, err := AssessObservedGovernorDemand(ctx, in, policy, roster, resources); err != nil || known {
		t.Fatal("missing actual player quote became false buildability", err)
	}
}
func TestObservedGovernorPlayerBuildKnowledgeOnlyRequiresReferencedTypes(t *testing.T) {
	for _, relevant := range []bool{false, true} {
		state, policy := ownedPlayerBuildState(t, func(r *rules.RuntimeRules) {
			for n := range r.Units {
				if !relevant && r.Units[n].ID == "medium" || relevant && r.Units[n].ID == "U0" {
					r.Units[n].RequiredGovernmentIDs = []string{"not-recorded"}
				}
			}
		})
		in := ownedRallyPassInput(t, state)
		frame, err := ObserveOwnedGovernorInventory(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		resources := retail.GovernorDemandInput{TotalProduction: 100, CityLimit: 10}
		for _, unit := range in.Projection.Rules.Units {
			resources.Units = append(resources.Units, retail.GovernorUnit{ID: unit.ID, FreightPerUnit: 100})
		}
		d, known, err := AssessObservedGovernorDemand(context.Background(), in, policy, frame, resources)
		if err != nil || known == relevant || !relevant && d.Roles[retail.RoleAir].BestID != "U0" {
			t.Fatalf("unrelated unknown blocked native policy, or relevant unknown was guessed: %+v/%v/%v", d, known, err)
		}
	}
}

func TestObservedGovernorPlayerBuildabilityRejectsForeignStaleOrIncompleteQuotes(t *testing.T) {
	for _, kind := range []string{"player", "revision", "turn", "pin", "schema", "missing", "duplicate", "unknown", "unknown-positive"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := ownedPlayerBuildState(t)
			in := ownedRallyPassInput(t, state)
			roster, err := ObserveOwnedGovernorInventory(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			q := in.Projection.UnitBuildability
			switch kind {
			case "player":
				q.PlayerID = "enemy"
			case "revision":
				q.Revision++
			case "turn":
				q.Turn++
			case "pin":
				q.RulesHash = "other"
			case "schema":
				q.Schema = "future"
			case "missing":
				q.Units = q.Units[:len(q.Units)-1]
			case "duplicate":
				q.Units[1] = q.Units[0]
			case "unknown":
				q.Units[0].ID = "not-in-rules"
			case "unknown-positive":
				q.Units[0].Known = false
				q.Units[0].CanBuild = true
			}
			resources := retail.GovernorDemandInput{}
			for _, unit := range in.Projection.Rules.Units {
				resources.Units = append(resources.Units, retail.GovernorUnit{ID: unit.ID, FreightPerUnit: 100})
			}
			if _, known, err := AssessObservedGovernorDemand(context.Background(), in, policy, roster, resources); err == nil || known {
				t.Fatal("unbound player quote supplied source best-type authority")
			}
		})
	}
}
