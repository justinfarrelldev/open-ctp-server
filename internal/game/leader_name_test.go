package game

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"strings"
	"testing"
)

func TestLeaderNameIsDedicatedCivilizationStateAndPublicIdentity(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePin()
	if err != nil {
		t.Fatal(err)
	}
	state, err := initialGameplayState(startingAdvanceSnapshot(), "sequential", pin, []GamePlayer{{AccountID: 7, Country: "Greeks", LeaderName: "  Queen Zoë  "}, {AccountID: 8, Country: "Romans", Controller: engine.ControllerAI}})
	if err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].LeaderName != "Queen Zoë" || state.Nations[1].LeaderName != "Julius Caesar" {
		t.Fatalf("leader names=%q,%q", state.Nations[0].LeaderName, state.Nations[1].LeaderName)
	}
	encoded, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.DecodeCanonicalStateJSON(encoded)
	if err != nil {
		t.Fatal(err)
	}
	projection, err := visibility.Project(restored, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projection.Players {
		if p.ID == "account-7" && p.LeaderName != "Queen Zoë" {
			t.Fatal("custom leader lost from public identity")
		}
		if p.ID == "account-8" && p.LeaderName != "Julius Caesar" {
			t.Fatal("civilization default lost from public identity")
		}
	}
	for _, bad := range []string{"line\nbreak", "bad\x00name", strings.Repeat("é", 129)} {
		if _, err := initialGameplayState(startingAdvanceSnapshot(), "sequential", pin, []GamePlayer{{AccountID: 7, Country: "Greeks", LeaderName: bad}, {AccountID: 8, Country: "Romans"}}); err == nil {
			t.Fatalf("invalid persisted leader accepted: %q", bad)
		}
	}
}
