package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestActualNativePartnerIndexOverridesLexicalStopAgreementOrder(t *testing.T) {
	state, policy := observedResearchStopsFixture(t)
	state.Players = append(state.Players, engine.Player{ID: "zzz", NationID: "zzz", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
	state.Nations = append(state.Nations, engine.Nation{ID: "zzz"})
	state.Phase.ActivePlayerOrder = append(state.Phase.ActivePlayerOrder, "zzz")
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state, err = engine.InitializeNativePlayerIndices(state, []string{"own", "zzz", "enemy"})
	if err != nil {
		t.Fatal(err)
	}
	accept := func(partner, id string) {
		state = observedResearchStopApply(t, state, "own", engine.CommandEstablishContact, map[string]string{"target_player_id": partner})
		state = observedResearchStopApply(t, state, "own", engine.CommandProposeAgreement, map[string]string{"proposal_id": id, "target_player_id": partner, "kind": "offer-stop-research", "advance_id": "Z"})
		state = observedResearchStopApply(t, state, partner, engine.CommandRespondAgreement, map[string]any{"proposal_id": id, "accept": true})
	}
	accept("enemy", "old-permitting-promise")
	for round := 0; round < 21; round++ {
		state = observedResearchStopApply(t, state, "own", engine.CommandRoundComplete, map[string]any{})
	}
	accept("zzz", "new-blocking-promise")
	in := ownedRallyPassInput(t, state)
	choice, err := PlanOwnedResearch(context.Background(), in, policy)
	// Source zzz/index2 is FIRST, despite enemy/index3 being lexical-first and
	// accepted earlier. Its age0 promise blocks Z; A is already owned by now.
	if err != nil || !choice.Known || choice.AdvanceID != "" || choice.PartnerOrderRequired {
		t.Fatal("actual native foreigner slot did not resolve conflicting first stop", choice, err)
	}
	// Canonical/DTO row order cannot change political callback order.
	rows := in.Projection.Diplomacy.OwnResearchStops.Agreements
	rows[0], rows[1] = rows[1], rows[0]
	again, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !again.Known || again.AdvanceID != choice.AdvanceID {
		t.Fatal("source decision followed snapshot matrix row order", again, err)
	}
	// Missing real slot keeps the old partial-knowledge behavior; no sorted guess.
	for i := range in.Projection.Players {
		if in.Projection.Players[i].ID == "zzz" {
			in.Projection.Players[i].NativeIndex = nil
		}
	}
	unknown, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || unknown.Known || !unknown.PartnerOrderRequired {
		t.Fatal("missing native identity was replaced by lexical player order", unknown, err)
	}
	// Known own1/zzz2 leave no free earlier positive slot for unknown enemy.
	// Its irrelevant missing identity must not suppress the proved FIRST zzz.
	for i := range in.Projection.Players {
		if in.Projection.Players[i].ID == "zzz" {
			index := 2
			in.Projection.Players[i].NativeIndex = &index
		}
		if in.Projection.Players[i].ID == "enemy" {
			in.Projection.Players[i].NativeIndex = nil
		}
	}
	proved, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !proved.Known || proved.AdvanceID != "" {
		t.Fatal("unreachable earlier unknown slot suppressed known first native partner", proved, err)
	}
}
