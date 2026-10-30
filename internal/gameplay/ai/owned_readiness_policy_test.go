package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func readinessPolicy(t *testing.T, level string) (*OriginalReadinessPolicy, *rules.OriginalAIProgram) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(`BASE { ReadinessLevel ` + level + ` MaxSupportCostPercent 0 } OVERLAY { ReadinessLevel 0 }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	strategy, err := program.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileOriginalReadinessPolicy(context.Background(), program, strategy)
	if err != nil {
		t.Fatal(err)
	}
	return policy, program
}
func TestOwnedReadinessUsesSourceLiteralNotInventedSupportCostReduction(t *testing.T) {
	for _, level := range []struct{ literal, want string }{{"0", "peace"}, {"1", "alert"}, {"2", "war"}} {
		t.Run(level.want, func(t *testing.T) {
			state, _ := ownedGovernorBuildFixture(t)
			policy, program := readinessPolicy(t, level.literal)
			state.AIControl.CatalogHash = program.ContentHash()
			for n := range state.Nations {
				if state.Nations[n].ID == "own" {
					state.Nations[n].Readiness = "alert"
					if level.want == "alert" {
						state.Nations[n].Readiness = "peace"
					}
				}
			}
			in := ownedRallyPassInput(t, state)
			step, err := PlanOwnedReadiness(context.Background(), in, policy)
			if err != nil || !step.Known || step.Readiness != level.want || step.Command == nil {
				t.Fatalf("source literal readiness: %+v/%v", step, err)
			}
			sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-readiness"), RNG: noSettlementCheckpointRNG{}}
			next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "set-source-readiness", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := engine.CanonicalStateJSON(next)
			next, err = engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			same, err := PlanOwnedReadiness(context.Background(), ownedRallyPassInput(t, next), policy)
			if err != nil || !same.Known || same.Command != nil || same.Readiness != level.want {
				t.Fatal("readiness acceptance/restart repeated policy command", err)
			}
			if level.want == "war" {
				strategy, _ := program.Strategy("BASE", []string{"OVERLAY"})
				over, err := CompileOriginalReadinessPolicy(context.Background(), program, strategy)
				if err != nil || over.Level() != 0 {
					t.Fatal("explicit source zero overlay lost", err)
				}
			}
		})
	}
}
func TestOwnedReadinessMissingMetadataAuthorityAndProvenanceStayUnknown(t *testing.T) {
	state, _ := ownedGovernorBuildFixture(t)
	for n := range state.Nations {
		if state.Nations[n].ID == "own" {
			state.Nations[n].Readiness = "peace"
		}
	}
	policy, program := readinessPolicy(t, "2")
	state.AIControl.CatalogHash = program.ContentHash()
	in := ownedRallyPassInput(t, state)
	for _, kind := range []string{"contract", "current", "advertisement", "foreign-policy", "payload"} {
		t.Run(kind, func(t *testing.T) {
			raw, _ := json.Marshal(in)
			var changed ControllerInput
			if err := json.Unmarshal(raw, &changed); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "contract":
				changed.Projection.Contract = nil
			case "current":
				changed.Projection.Diplomacy.Readiness = ""
			case "advertisement":
				changed.Projection.LegalActions = nil
			case "foreign-policy":
				changed.CatalogHash = "foreign"
			case "payload":
				for n := range changed.Projection.LegalActions {
					if changed.Projection.LegalActions[n].Command == engine.CommandSetReadiness {
						changed.Projection.LegalActions[n].Payload = []byte(`{"readiness":"war","extra":1}`)
					}
				}
			}
			step, err := PlanOwnedReadiness(context.Background(), changed, policy)
			if kind == "foreign-policy" || kind == "payload" {
				if err == nil {
					t.Fatal("unbound policy/body admitted")
				}
			} else if err != nil || step.Known || step.Command != nil {
				t.Fatal("unknown readiness/native authority guessed", err)
			}
		})
	}
}
