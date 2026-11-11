package visibility

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestClassicUnionIdentityCannotChangeRetailNativeOrUnknownActorPolicy(t *testing.T) {
	state := fixtureState()
	state.Players[0].Controller = engine.ControllerAI
	for _, projection := range []Projection{
		{Rules: &RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}},
		{Rules: &RulesProjection{DiplomaticCommandsVersion: rules.OriginalDiplomaticCommandsVersion}},
	} {
		if got := legacyUnionProposalPrefix(state, projection, "a"); got != "client-union-" {
			t.Fatal("classic compatibility changed selected newer policy", got)
		}
	}
	if got := legacyUnionProposalPrefix(state, Projection{}, "unknown"); got != "client-union-" {
		t.Fatal("missing actor gained AI identity", got)
	}
}

// Classic AI historically minted this ordinary identity. Honoring legal
// actions must preserve that ID in the action rather than change old replays.
func TestClassicAIUnionActionRetainsPinnedIdentityWhileHumanKeepsClientIdentity(t *testing.T) {
	for _, controller := range []string{engine.ControllerAI, engine.ControllerHuman} {
		t.Run(controller, func(t *testing.T) {
			state := fixtureState()
			state.Players[0].Controller = controller
			state.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
			state.Diplomacy = []engine.DiplomaticRelation{{ID: "a:b", PlayerAID: "a", PlayerBID: "b", Contact: true, Treaty: "peace"}}
			projection, err := Project(state, "a")
			if err != nil {
				t.Fatal(err)
			}
			want := "client-union-a-b"
			if controller == engine.ControllerAI {
				want = "ai-union-a-b"
			}
			for _, action := range projection.LegalActions {
				if action.Command != engine.CommandProposeAgreement {
					continue
				}
				var payload struct {
					Kind string `json:"kind"`
					ID   string `json:"proposal_id"`
				}
				if err := json.Unmarshal(action.Payload, &payload); err != nil {
					t.Fatal(err)
				}
				if payload.Kind != "union" {
					continue
				}
				if payload.ID != want {
					t.Fatalf("advertised ID = %s, want %s", payload.ID, want)
				}
				return
			}
			t.Fatal("missing ordinary union action")
		})
	}
}
