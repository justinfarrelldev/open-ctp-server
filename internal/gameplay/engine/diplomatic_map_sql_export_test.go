package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeMapSQLBodyFixture is a TEST-ONLY bridge for external-package SQL tests.
// Both actors are AI before genuine identity birth. No progress factory, work
// transition, discovery callback or autonomous policy selection is supplied.
func NativeMapSQLBodyFixture(t *testing.T) State {
	t.Helper()
	s := runtimeStartedState(t)
	s.Phase.ActivePlayerOrder = []string{"account-7", "account-8"}
	for n := range s.Players {
		s.Players[n].ID = s.Phase.ActivePlayerOrder[n]
		s.Players[n].Controller = ControllerAI
	}
	s, _ = diplomaticProtocolStateFixture(t, s, nil)
	s.AIControl.GameID = 44
	s = diplomaticSourceFrameConfiguredFixture(t, s, func(r *rules.RuntimeRules) {
		r.NativeMapSharingVersion = rules.NativeMapSharingVersion
		for n := range r.Units {
			r.Units[n].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
		}
	})
	s.Phase.Mode = turns.ModeSimultaneous
	return s
}

// NativeMapSQLBody applies actual protocol/management writers BELOW private
// AI-work admission and returns their real emitted events. Never used by
// production. The companion public-admission test must continue to deny it.
func NativeMapSQLBody(t *testing.T, s State, actor, kind, body string) (State, []Event) {
	t.Helper()
	return applyNativeResolverBodyEventsFixture(t, s, actor, kind, body)
}

func TestNativeMapSQLFixtureCannotAdmitUnboundPublicAICommand(t *testing.T) {
	s := NativeMapSQLBodyFixture(t)
	before, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	command := fixtureCommand()
	command.ActorPlayerID = "account-7"
	command.Type = CommandEstablishContact
	command.Payload = json.RawMessage(`{"target_player_id":"account-8"}`)
	sources := fixtureSources()
	if _, _, _, err := ApplyContext(context.Background(), s, command, s.Rules, sources); err == nil || !strings.Contains(err.Error(), "original work CAS and locked source factory") {
		t.Fatal("test fixture admitted an unbound AI command", err)
	}
	after, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("denied command mutated state or consumed IDs")
	}
}
