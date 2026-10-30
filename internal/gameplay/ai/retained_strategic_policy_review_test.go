package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"reflect"
	"strings"
	"testing"
)

func TestRetainedBarbarianNextDoesNotRequireUnusedDynamicObserverPredicates(t *testing.T) {
	program := strategicPolicyProgram(t, false)
	memory, _, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_ZERO")
	if err != nil {
		t.Fatal(err)
	}
	next, policy, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, retail.StrategicObservation{})
	if err != nil || next.Composition.Base != "STRATEGY_BARBARIAN" || policy.PersonalityOrdinal != 0 || len(policy.Selection.States) != 0 {
		t.Fatal("source direct barbarian SetStrategy read unused dynamic observer facts", err)
	}
}
func TestRetainedBarbarianNextCannotCarryNonexistentPastOverlayHistory(t *testing.T) {
	program := strategicPolicyProgram(t, false)
	memory, _, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_ZERO")
	if err != nil {
		t.Fatal(err)
	}
	memory.Composition.Overlays = []string{"STRATEGY_DEFENSE_VERY_HIGH"}
	if _, _, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, strategicPolicyFacts()); err == nil {
		t.Fatal("ordinal0 source Next calls SetStrategy(BARBARIAN), never admits past overlays")
	}
}
func TestRetainedStrategicPolicyRejectsForeignBasePinUnknownPredicatesAndCancellation(t *testing.T) {
	program := strategicPolicyProgram(t, false)
	memory, _, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_LEADER")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"base", "pin", "version", "personality", "unknown-predicate", "canceled"} {
		t.Run(kind, func(t *testing.T) {
			prior := memory
			prior.Composition.Overlays = append([]string{}, memory.Composition.Overlays...)
			facts := strategicPolicyFacts()
			ctx := context.Background()
			switch kind {
			case "base":
				prior.Composition.Base = "STRATEGY_BARBARIAN"
			case "pin":
				prior.Composition.CatalogHash = strings.Repeat("a", 64)
			case "version":
				prior.Composition.Version = "future"
			case "personality":
				prior.PersonalityID = "personality_leader"
			case "unknown-predicate":
				facts.MaximumThreat = nil
			case "canceled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			before := prior
			before.Composition.Overlays = append([]string{}, prior.Composition.Overlays...)
			next, _, err := AdvanceOriginalStrategicPolicy(ctx, program, prior, facts)
			if err == nil || next.PersonalityID != "" {
				t.Fatal("foreign/noncanonical/incomplete/canceled retained source strategy advanced", kind, next, err)
			}
			if !reflect.DeepEqual(before, prior) {
				t.Fatal("rejected next changed previous retained state")
			}
		})
	}
}
