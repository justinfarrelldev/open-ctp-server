package ai

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestClassicUnionKeepsCandidateReceiptIdentityButRequiresAdvertisedPayload(t *testing.T) {
	raw := json.RawMessage(`{"kind":"union","proposal_id":"ai-union-a-b","target_player_id":"b"}`)
	p := visibility.Projection{Diplomacy: &visibility.DiplomacyProjection{Relations: []visibility.DiplomacyRelationProjection{{TargetPlayerID: "b", Treaty: "peace"}}}, LegalActions: []visibility.ActionProjection{{Command: engine.CommandProposeAgreement, EntityID: "a", TargetID: "b", Payload: raw}}}
	candidates := diplomacyCandidates(p, "a")
	if len(candidates) != 1 || candidates[0].EntityID != "b" || candidates[0].TargetID != "union" || !bytes.Equal(candidates[0].Payload, raw) {
		t.Fatal("classic deterministic candidate identity changed", candidates)
	}
	p.LegalActions = nil
	if got := diplomacyCandidates(p, "a"); len(got) != 0 {
		t.Fatal("identity compatibility bypassed actual action permission", got)
	}
}
