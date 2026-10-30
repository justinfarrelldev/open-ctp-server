package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func warHistoryState(t *testing.T) State {
	t.Helper()
	s := aiProductionReplacementFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(s.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.WarHistoryVersion = rules.OriginalWarHistoryVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	return s
}
func ownWarHistory(t *testing.T, s State) *DiplomaticWarHistory {
	t.Helper()
	for _, relation := range s.Diplomacy {
		if relation.PlayerAID == "player-a" && relation.PlayerBID == "player-b" {
			return relation.WarHistory
		}
	}
	t.Fatal("war relation absent")
	return nil
}

// DeclareWar sets agreement.start to current round; native duration is round-
// start (NOT +1). Repeated declarations must not reset it; peace/redeclaration
// and policy conversions retain independently known dates.
func TestOrdinaryWarHistoryStartRepeatPeaceRedeclarePolicyAndCanonicalRestart(t *testing.T) {
	s := warHistoryState(t)
	command := fixtureCommand()
	command.Type = CommandSetWar
	command.ID = "history-war"
	command.Payload = []byte(`{"target_player_id":"player-b","at_war":true}`)
	next, _, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	history := ownWarHistory(t, next)
	if history == nil || history.Version != rules.OriginalWarHistoryVersion || history.StartedTurn == nil || *history.StartedTurn != s.Phase.Turn || history.LastEndedTurn != nil {
		t.Fatal("ordinary war omitted exact new agreement start")
	}
	if len(s.Diplomacy) != 0 {
		t.Fatal("war date mutated caller")
	}
	next.Phase.Turn++
	roundtrip := next.WithTurnPolicyState(next.AsTurnPolicyState())
	if *ownWarHistory(t, roundtrip).StartedTurn != s.Phase.Turn {
		t.Fatal("turn resolver roundtrip erased war start")
	}
	command.ID = "history-repeat"
	next, _, _, err = Apply(roundtrip, command, roundtrip.Rules, fixtureSources())
	if err != nil || *ownWarHistory(t, next).StartedTurn != s.Phase.Turn {
		t.Fatal("repeated declaration reset duration", err)
	}
	command.ID = "history-peace"
	command.Payload = []byte(`{"target_player_id":"player-b","at_war":false}`)
	ended, _, _, err := Apply(next, command, next.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	history = ownWarHistory(t, ended)
	if history.LastEndedTurn == nil || *history.LastEndedTurn != next.Phase.Turn || *history.StartedTurn != s.Phase.Turn {
		t.Fatal("accepted peace lost exact observed end/start")
	}
	command.ID = "history-redeclare"
	command.Payload = []byte(`{"target_player_id":"player-b","at_war":true}`)
	restarted, _, _, err := Apply(ended, command, ended.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	history = ownWarHistory(t, restarted)
	if *history.StartedTurn != restarted.Phase.Turn || history.LastEndedTurn == nil {
		t.Fatal("actual redeclaration did not create fresh start/retain prior end")
	}
	raw, err := CanonicalStateJSON(restarted)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil || *ownWarHistory(t, loaded).StartedTurn != restarted.Phase.Turn {
		t.Fatal("canonical restart lost exact optional war history", err)
	}
}
func TestWarHistoryLegacyOmissionAndNoRestartOfUnrecordedActiveWar(t *testing.T) {
	s := aiProductionReplacementFixture(t)
	setWarState(&s, "player-a", "player-b", true)
	raw, err := CanonicalStateJSON(s)
	if err != nil || strings.Contains(string(raw), "war_history") {
		t.Fatal("legacy war silently activated timing profile", err)
	}
	profile := warHistoryState(t)
	profile.Policy.Wars = s.Policy.Wars
	profile.Diplomacy = s.Diplomacy
	command := fixtureCommand()
	command.ID = "repeat-unknown-old-war"
	command.Type = CommandSetWar
	command.Payload = []byte(`{"target_player_id":"player-b","at_war":true}`)
	next, _, _, err := Apply(profile, command, profile.Rules, fixtureSources())
	if err != nil || ownWarHistory(t, next) != nil {
		t.Fatal("loading/repeating a pre-profile war fabricated its start", err)
	}
	command.Payload = []byte(`{"target_player_id":"player-b","at_war":false}`)
	next, _, _, err = Apply(next, command, next.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	history := ownWarHistory(t, next)
	if history == nil || history.StartedTurn != nil || history.LastEndedTurn == nil {
		t.Fatal("known observed end invented prior unknown start")
	}
}
