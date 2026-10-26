package game

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestRetailDifficultyStartsAIWithSourceGoldNotHumanGoldOrPublicWorks(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	for i, id := range []string{"beginner", "easy", "medium", "hard", "very-hard", "impossible"} {
		pin, err := serverRuntimePinForSetupRules(fmt.Sprintf(`["difficulty:%s"]`, id))
		if err != nil {
			t.Fatal(err)
		}
		state, err := initialGameplayState(startingAdvanceSnapshot(), "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 8, Controller: engine.ControllerAI}})
		if err != nil {
			t.Fatal(err)
		}
		if state.Nations[0].Gold != 100 || state.Nations[1].Gold != []int{300, 200, 500, 1000, 2000, 8000}[i] {
			t.Fatalf("%s gold human=%d AI=%d", id, state.Nations[0].Gold, state.Nations[1].Gold)
		}
		if state.Nations[0].PublicWorks != 0 || state.Nations[1].PublicWorks != []int{0, 0, 0, 200, 200, 500}[i] {
			t.Fatalf("%s gold was incorrectly copied into public works", id)
		}
		// gameinit.cpp's network branch uses explicit participant settlers, not the
		// singleplayer location-score extra-settler policy.
		if len(state.Units) != 2 {
			t.Fatalf("%s ignored explicit multiplayer settler count", id)
		}
	}
}
