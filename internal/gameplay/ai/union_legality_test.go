package ai

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func unionProjection() visibility.Projection {
	return visibility.Projection{Diplomacy: &visibility.DiplomacyProjection{Relations: []visibility.DiplomacyRelationProjection{{TargetPlayerID: "barbarian-contact"}, {TargetPlayerID: "normal"}}}}
}
func unionCandidates(t *testing.T, projection visibility.Projection) []Candidate {
	t.Helper()
	raw, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	planned, err := Plan(raw, "own")
	if err != nil {
		t.Fatal(err)
	}
	var result []Candidate
	for _, c := range planned {
		var payload struct {
			Kind string `json:"kind"`
		}
		if c.Type == engine.CommandProposeAgreement && json.Unmarshal(c.Payload, &payload) == nil && payload.Kind == "union" {
			result = append(result, c)
		}
	}
	return result
}
func TestUnionContactWithoutAdvertisedPermissionNeverCreatesProposal(t *testing.T) {
	// The viewer need not have a public barbarian flag/foreign roster. Contact
	// alone cannot bypass the server's legal-action filtering (game137 regression).
	if got := unionCandidates(t, unionProjection()); len(got) != 0 {
		t.Fatal("contact invented union permission", len(got))
	}
}
func TestUnionUsesExactAdvertisedPayloadForNormalPlayerOnly(t *testing.T) {
	projection := unionProjection()
	raw := json.RawMessage(`{"proposal_id":"advertised-unused-id","target_player_id":"normal","kind":"union"}`)
	projection.LegalActions = []visibility.ActionProjection{{Command: engine.CommandProposeAgreement, EntityID: "own", TargetID: "normal", Payload: raw}}
	got := unionCandidates(t, projection)
	if len(got) != 1 || got[0].EntityID != "own" || got[0].TargetID != "normal" || got[0].Score != 430 || string(got[0].Payload) != string(raw) {
		t.Fatal("normal union did not use the actual legal action", got)
	}
	got[0].Payload[0] = 'X'
	if raw[0] != '{' {
		t.Fatal("candidate borrowed mutable legal payload")
	}
}
func TestUnionRejectsMismatchedMalformedOrOtherActionPermissions(t *testing.T) {
	for _, kind := range []string{"wrong-command", "wrong-actor", "wrong-target", "missing-id", "other-kind", "malformed", "pending", "already-united"} {
		t.Run(kind, func(t *testing.T) {
			projection := unionProjection()
			action := visibility.ActionProjection{Command: engine.CommandProposeAgreement, EntityID: "own", TargetID: "normal", Payload: json.RawMessage(`{"proposal_id":"legal","target_player_id":"normal","kind":"union"}`)}
			switch kind {
			case "wrong-command":
				action.Command = engine.CommandPass
			case "wrong-actor":
				action.EntityID = "foreign"
			case "wrong-target":
				action.TargetID = "barbarian-contact"
			case "missing-id":
				action.Payload = json.RawMessage(`{"target_player_id":"normal","kind":"union"}`)
			case "other-kind":
				action.Payload = json.RawMessage(`{"proposal_id":"legal","target_player_id":"normal","kind":"trade"}`)
			case "malformed":
				action.Payload = json.RawMessage(`null`)
			case "pending":
				projection.Diplomacy.Proposals = []visibility.DiplomacyProposalProjection{{ID: "pending", Kind: "union", FromPlayerID: "normal", ToPlayerID: "own"}}
			case "already-united":
				projection.Diplomacy.Relations[1].Treaty = "union"
			}
			projection.LegalActions = []visibility.ActionProjection{action}
			if got := unionCandidates(t, projection); len(got) != 0 {
				t.Fatal("unrelated/invalid permission created union", got)
			}
		})
	}
}
