package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

// Test-only entry BELOW private AI-work admission. No factory, callback, work
// transition or outcome is fabricated. Real protocol writers and turn-policy
// mechanics construct the scenario; production ApplyContext must still reject
// these same unadmitted AI commands (asserted separately below). This cannot
// establish full native-controller acceptance.
func applyNativeResolverBodyFixture(t *testing.T, state State, actor, kind, body string) State {
	t.Helper()
	command := fixtureCommand()
	command.ActorPlayerID, command.Type, command.Payload = actor, kind, json.RawMessage(body)
	sources := fixtureSources()
	sources.context = context.Background()
	runtime, err := prepareApply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(kind, err)
	}
	next, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	next, err = WithQueueIdentities(next)
	if err != nil {
		t.Fatal(err)
	}
	if immediateManagement(runtime, command) {
		next, _, _, err = applyManagementCommand(next, command, runtime, sources)
	} else if kind == CommandRoundComplete {
		next, _, _, err = applyPolicyCommand(next, command, runtime, sources)
	} else if kind == CommandSetWar {
		var event string
		var payload json.RawMessage
		var combat *CombatResult
		event, payload, combat, err = applyValidatedMutation(&next, command, runtime, sources)
		if err == nil {
			err = scheduleNativeDiplomaticNuclearIntents(&next, actor, runtime, sources)
		}
		if err == nil {
			next, _, _, err = finalizeApply(next, command, event, payload, combat, sources)
		}
	} else {
		t.Fatal("unsupported resolver fixture body", kind)
	}
	if err != nil {
		t.Fatal(kind, err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func followNativeResolverDestroyFixture(t *testing.T, s State) State {
	t.Helper()
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
		t.Fatal(err)
	}
	phase := nativeParticipantPolicy(&s, "player-a").PolicyPhase
	payload, err := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	if err != nil {
		t.Fatal(err)
	}
	return applyNativeResolverBodyFixture(t, s, "player-a", CommandDiplomaticFollowThrough, string(payload))
}

func TestNativeDiplomaticNuclearResolverFixtureCannotAdmitPublicAICommand(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
	before, _ := CanonicalStateJSON(s)
	command := fixtureCommand()
	command.Type, command.Payload = CommandSetEmbargo, json.RawMessage(`{"target_player_id":"player-b","embargo":true}`)
	sources := fixtureSources()
	if _, _, _, err := ApplyContext(context.Background(), s, command, s.Rules, sources); err == nil || !strings.Contains(err.Error(), "original work CAS and locked source factory") {
		t.Fatal("resolver fixture laundered public AI admission", err)
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("unadmitted public command published work or effects")
	}
}
