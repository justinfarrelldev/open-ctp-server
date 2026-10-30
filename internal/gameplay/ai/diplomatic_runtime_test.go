package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func diplomaticRuntimeProgram(t *testing.T) *rules.OriginalAIProgram {
	return diplomaticRuntimeProgramWithReject(t, "50")
}
func diplomaticRuntimeProgramWithReject(t *testing.T, reject string) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte("PERSONALITY_ZERO {} PERSONALITY_PEACEFUL { Conquest:Passive Alignment:Good Trustworthiness:Lawful }")
	files["diplomacyproposal.txt"] = []byte("PROPOSAL_OFFER_STOP_RESEARCH {}")
	files["diplomacy.txt"] = []byte("DIPLOMACY_DEFAULT { ProposalElement { Proposal PROPOSAL_OFFER_STOP_RESEARCH AcceptPriority 1 RejectPriority " + reject + " } } DIPLOMACY_MAKE_FRIEND { Inherit DIPLOMACY_DEFAULT } DIPLOMACY_PROVOKE_WAR { Inherit DIPLOMACY_DEFAULT }")
	cat, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(cat)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func diplomaticRuntimeInput(p *rules.OriginalAIProgram) ControllerInput {
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", CatalogHash: p.ContentHash(), Projection: visibility.Projection{Players: []visibility.PlayerIdentity{{ID: "own"}, {ID: "enemy"}}, ViewerPlayerID: "own", Turn: 1, Diplomacy: &visibility.DiplomacyProjection{DiplomaticHistoryVersion: engine.AIDiplomaticObservationVersion}}}
}
func TestDiplomaticRuntimeExactReceiptAndSourceGenericTie(t *testing.T) {
	// Foreigner::ConsiderResponse is STRICT >; reverse hook registration invokes
	// Reject before Accept. Generic accept is literal50, NOT AcceptPriority1.
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	input := diplomaticRuntimeInput(p)
	memory, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 2
	input.Projection.Revision = 2
	f := engine.AIDiplomaticObservation{PlayerID: "own", Kind: "proposed", Turn: 1, FromPlayerID: "other", ToPlayerID: "own", ProposalID: "p", Term: "offer-stop-research", AdvanceID: "a", CreatedTurn: 1}
	input.Projection.Diplomacy.Proposals = []visibility.DiplomacyProposalProjection{{ID: "p", FromPlayerID: "other", ToPlayerID: "own", Kind: f.Term, AdvanceID: "a", CreatedTurn: func() *int { v := 1; return &v }()}}
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion, GameID: 44, PlayerID: "own", RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: 2, From: DiplomaticHistoryCursor{ActorOrdinal: -1}, Next: DiplomaticHistoryCursor{Sequence: 2, ActorOrdinal: -1}, Complete: true, Diplomacy: []DiplomaticHistoryEntry{{Sequence: 2, Revision: 2, Observation: f}}}
	memory, err = ReplayDiplomaticHistory(ctx, input, p, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := PlanDiplomaticReaction(ctx, input, p, memory)
	if err != nil || candidate == nil || string(candidate.Payload) != `{"proposal_id":"p","accept":false}` {
		t.Fatalf("source tie response %+v %v", candidate, err)
	}
	state := memory.Snapshot()
	if state.Peers[0].Trust != nil || state.Peers[0].RegardKnown || state.Peers[0].WarDesire.Known || state.Peers[0].History != nil {
		t.Fatal("missing attack/intelligence reconstructed as certainty")
	}
	if len(state.Results) != 0 {
		t.Fatal("proposal received accepted-result credit")
	}
	input.Projection.Diplomacy.Proposals = nil
	if _, err := PlanDiplomaticReaction(ctx, input, p, memory); err == nil {
		t.Fatal("disappeared proposal manufactured result")
	}
}
