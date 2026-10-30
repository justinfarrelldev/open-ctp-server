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

func observedResearchStopsFixture(t *testing.T) (engine.State, *OriginalResearchPolicy) {
	t.Helper()
	state, policy := ownedResearchFixture(t, "Lawful")
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state, err = engine.InitializeResearchStops(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, policy
}
func observedResearchStopApply(t *testing.T, state engine.State, actor, command string, payload any) engine.State {
	t.Helper()
	raw, _ := json.Marshal(payload)
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-research-stop-" + command + actor, ActorPlayerID: actor, Type: command, Payload: raw}, state.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("source-stops"), RNG: noSettlementCheckpointRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestOwnedResearchActualEmptyStopBaselineAndAcceptedPromiseDriveLawfulChoice(t *testing.T) {
	state, policy := observedResearchStopsFixture(t)
	step, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !step.Known || step.AdvanceID != "Z" || step.Command == nil {
		t.Fatal("actual COMPLETE empty own stop baseline did not resolve source choice", step, err)
	}
	state = observedResearchStopApply(t, state, "own", engine.CommandEstablishContact, map[string]string{"target_player_id": "enemy"})
	state = observedResearchStopApply(t, state, "own", engine.CommandProposeAgreement, map[string]string{"proposal_id": "stop-Z", "target_player_id": "enemy", "kind": "offer-stop-research", "advance_id": "Z"})
	before, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || before.AdvanceID != "Z" {
		t.Fatal("unaccepted proposal constrained actual research", err)
	}
	state = observedResearchStopApply(t, state, "enemy", engine.CommandRespondAgreement, map[string]any{"proposal_id": "stop-Z", "accept": true})
	blocked, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !blocked.Known || blocked.AdvanceID != "A" || blocked.Command != nil {
		t.Fatal("accepted source duration0 promise did not skip Z/retain current A", blocked, err)
	}
	// Real ordinary year completions: generic >20 wins even for Lawful (not >50).
	for round := 0; round < 21; round++ {
		state = observedResearchStopApply(t, state, "own", engine.CommandRoundComplete, map[string]any{})
		if round == 19 {
			at20, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
			if err != nil || !at20.Known || at20.AdvanceID != "" {
				t.Fatal("actual duration20 falsely permitted Z or invented alternative", at20, err)
			}
		}
	}
	allowed, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !allowed.Known || allowed.AdvanceID != "Z" {
		t.Fatal("actual duration21 source lawful else-if chronology wrong", allowed, err)
	}
	raw, _ := engine.CanonicalStateJSON(state)
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || again.AdvanceID != allowed.AdvanceID {
		t.Fatal("native stop choice changed on canonical restart", err)
	}
}
