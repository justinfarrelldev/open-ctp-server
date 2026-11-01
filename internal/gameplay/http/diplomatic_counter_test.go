package gameplayhttp

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticCounterRouteMatchesClosedOrdinaryBody(t *testing.T) {
	route, ok := commands["counter-agreement"]
	if !ok || route.kind != engine.CommandCounterAgreement {
		t.Fatal("ordinary human/AI counter route missing")
	}
	for _, key := range []string{"proposal_id", "second", "session_id", "expected_revision", "command_id", "idempotency_key"} {
		if !route.allowed[key] {
			t.Fatal("native counter field dropped", key)
		}
	}
	for _, key := range []string{"from_player_id", "to_player_id", "first", "generation", "chance", "lawful", "personality_id", "rng_state"} {
		if route.allowed[key] {
			t.Fatal("counter admitted orientation/identity/private authority override", key)
		}
	}
}
