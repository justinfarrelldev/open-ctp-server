package gameplayhttp

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticSharedThreatAndEmbargoRoutesNeverAcceptPrivatePolicyOverrides(t *testing.T) {
	cases := []struct {
		route, kind string
		keys        []string
	}{{"threaten-agreement", engine.CommandThreatenAgreement, []string{"proposal_id", "threat"}}, {"respond-threat", engine.CommandRespondThreat, []string{"proposal_id", "accept"}}, {"set-embargo", engine.CommandSetEmbargo, []string{"target_player_id", "embargo"}}, {"diplomatic-follow-through", engine.CommandDiplomaticFollowThrough, []string{"target_player_id", "phase_generation", "threats"}}}
	for _, test := range cases {
		route, ok := commands[test.route]
		if !ok || route.kind != test.kind {
			t.Fatal("ordinary shared route missing", test.route)
		}
		for _, key := range test.keys {
			if !route.allowed[key] {
				t.Fatal("actual public native field missing", test.route, key)
			}
		}
		for _, key := range []string{"lawful", "chance", "fear", "personality_id", "rng_state", "attributes_frame", "native_identity_hash", "diplomatic_physical"} {
			if route.allowed[key] {
				t.Fatal("private policy/physical permission override admitted", test.route, key)
			}
		}
	}
}
