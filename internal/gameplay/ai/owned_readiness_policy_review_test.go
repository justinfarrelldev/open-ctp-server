package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOriginalReadinessMissingInvalidAndForeignStrategyReject(t *testing.T) {
	for _, body := range []string{`BASE {} OVERLAY {}`, `BASE { ReadinessLevel -1 } OVERLAY {}`, `BASE { ReadinessLevel 3 } OVERLAY {}`} {
		files := originalPolicyTestFiles()
		files["strategies.txt"] = []byte(body)
		catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
		if err != nil {
			t.Fatal(err)
		}
		program, err := rules.NewOriginalAIProgram(catalog)
		if err != nil {
			t.Fatal(err)
		}
		strategy, _ := program.Strategy("BASE", nil)
		if _, err := CompileOriginalReadinessPolicy(context.Background(), program, strategy); err == nil {
			t.Fatal("AI-012 absent/invalid ReadinessLevel defaulted to indeterminate/peace")
		}
	}
	_, one := readinessPolicy(t, "1")
	_, two := readinessPolicy(t, "2")
	foreign, _ := one.Strategy("BASE", nil)
	if _, err := CompileOriginalReadinessPolicy(context.Background(), two, foreign); err == nil {
		t.Fatal("foreign same-named active strategy accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	own, _ := two.Strategy("BASE", nil)
	if _, err := CompileOriginalReadinessPolicy(ctx, two, own); err != context.Canceled {
		t.Fatal("canceled policy compilation succeeded", err)
	}
}
func TestOwnedReadinessIgnoresIrrelevantEconomyRosterAndForeignBytes(t *testing.T) {
	state, _ := ownedGovernorBuildFixture(t)
	for n := range state.Nations {
		if state.Nations[n].ID == "own" {
			state.Nations[n].Readiness = "peace"
		}
	}
	policy, program := readinessPolicy(t, "2")
	state.AIControl.CatalogHash = program.ContentHash()
	in := ownedRallyPassInput(t, state)
	before, err := PlanOwnedReadiness(context.Background(), in, policy)
	if err != nil || before.Command == nil {
		t.Fatal(err)
	}
	first, _ := json.Marshal(before)
	in.Projection.Units = append(in.Projection.Units, visibility.UnitProjection{ID: "FOREIGN_PRIVATE_CANARY", OwnerID: "enemy", Health: 999999})
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "FOREIGN_PRIVATE_CITY", OwnerID: "enemy", Population: 999999})
	in.Projection.Diplomacy.Gold = 0
	in.Projection.Research = nil
	after, err := PlanOwnedReadiness(context.Background(), in, policy)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(after)
	if !bytes.Equal(first, second) || bytes.Contains(second, []byte("PRIVATE")) {
		t.Fatal("native dead support branch/foreign roster invented a new readiness decision")
	}
	before.Command.Payload[0] = '['
	again, err := PlanOwnedReadiness(context.Background(), in, policy)
	if err != nil || again.Command.Payload[0] != '{' {
		t.Fatal("command payload aliased ordinary advertisement", err)
	}
}
