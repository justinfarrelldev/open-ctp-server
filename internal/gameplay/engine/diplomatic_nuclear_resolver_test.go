package engine

import (
	"bytes"
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"testing"
	"time"
)

func sourcePendingNuclearFixture(t *testing.T, mode string) State {
	t.Helper()
	base := diplomaticNuclearIntentFixture(t)
	// Select AI before genuine identity/cursor/physical rebirth. This is body
	// coverage, not admission of an autonomous AI policy choice.
	base.Players[0].Controller = ControllerAI
	s := diplomaticSourceFrameFixture(t, base)
	s.Phase.Mode = mode
	var err error
	s, err = InitializeDiplomaticHistoryV3(s)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"trade"}`)
	s = applyNativeResolverBodyFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":false}`)
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"dip:1:2:1","threat":{"kind":"destroy-city","city_id":"target"}}`)
	return applyNativeResolverBodyFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"dip:1:2:1","accept":false}`)
}

func TestNativeDiplomaticNuclearResolverRequiresActualBoundOrdinaryTrial(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
	s = followNativeResolverDestroyFixture(t, s)
	s = resolveNativeNuclearQueuedFixture(t, s)
	// The actual after-current ordinary body must finish the pending flight, not
	// leave the source intent permanently pending or cancel on its own consumption.
	p := nativeParticipantPolicy(&s, "player-a")
	if len(p.NuclearAttempts) != 1 || p.NuclearAttempts[0].Status != "launched" || !*p.HasLaunchedNukes {
		t.Fatal("actual after-current launch missing", p.NuclearAttempts)
	}
	if _, alive := unitByID(s, "weapon"); alive {
		t.Fatal("accepted weapon not consumed")
	}
	frame, err := CurrentNativeSourceExecutionFrame(s)
	if err == nil {
		if err := ResolveNativeDiplomaticNuclearIntents(context.Background(), &s, frame); err == nil {
			t.Fatal("persisted outcome scope injected hostile body")
		}
	}
}

func TestNativeDiplomaticNuclearResolverProtectedAndApproachCrashAreNotLaunch(t *testing.T) {
	for _, kind := range []string{"protected", "approach-crash"} {
		t.Run(kind, func(t *testing.T) {
			s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
			if kind == "protected" {
				s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
			} else {
				s.Units[0].Fuel = 1
			}
			s = followNativeResolverDestroyFixture(t, s)
			s = resolveNativeNuclearQueuedFixture(t, s)
			p := nativeParticipantPolicy(&s, "player-a")
			want := "fizzle"
			if kind == "approach-crash" {
				want = "crashed"
			}
			if p.NuclearAttempts[0].Status != want || *p.HasLaunchedNukes {
				t.Fatal("false launch or own removal cancelled flight", p.NuclearAttempts)
			}
		})
	}
}

func TestNativeDiplomaticNuclearOutcomesCannotStartHostileOrLaunderCallerBinding(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
	frame, _ := CurrentNativeSourceExecutionFrame(s)
	before, _ := CanonicalStateJSON(s)
	if err := ResolveNativeDiplomaticNuclearIntents(context.Background(), &s, frame); err == nil {
		t.Fatal("unbound source stage granted nuclear body")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("unbound resolver mutated state")
	}
	c := Command{SchemaVersion: CommandSchemaV1, ID: "forged", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: []byte(`{"unit_id":"weapon","target_city_id":"target","target_tile_id":"target-tile"}`), NativeDiplomaticIntent: &NativeDiplomaticNuclearQueueReference{PhaseGeneration: 1, TargetPlayerID: "player-b"}}
	if _, _, _, err := ApplyContext(context.Background(), s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("caller minted internal queued execution ref")
	}
}

// Real policy-minted queued envelope and actual ResolvedCommands body. This is
// source-body acceptance, NOT a successful end/year callback or native game.
func resolveNativeNuclearQueuedFixture(t *testing.T, s State) State {
	t.Helper()
	policy, err := turns.New(s.Phase.Mode, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	current := s.AsTurnPolicyState()
	current, _, err = policy.Apply(current, turns.Command{Kind: turns.CommandEarlyEnd, ActorID: "player-a"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	current, result, err := policy.Apply(current, turns.Command{Kind: turns.CommandEarlyEnd, ActorID: "player-b"}, time.Time{})
	if err != nil || !result.Resolved {
		t.Fatal(result, err)
	}
	runtime, _ := runtimeRulesForState(s)
	s, err = withNativeSourceResolvedPolicy(s, current, true, runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Phase.ResolutionLocked = true
	for _, q := range result.ResolvedCommands {
		c, err := decodeQueuedCommand(q)
		if err != nil {
			t.Fatal(err)
		}
		sources := fixtureSources()
		sources.context = context.Background()
		sources.nativeNuclearQueue = c.NativeDiplomaticIntent
		trial, _, _, err := planningCommandTrial(s, c, runtime, sources)
		if err != nil {
			t.Fatal(err)
		}
		s = trial
	}
	return s
}

func TestNativeDiplomaticNuclearHybridFutureWaitDoesNotQueueGrantOrDrawAgain(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeHybrid)
	s = followNativeResolverDestroyFixture(t, s)
	calls := s.RetailRNG.Calls
	movement, fuel := s.Units[0].Movement, s.Units[0].Fuel
	if len(s.Policy.Queue) != 0 || nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0].Status != "pending" {
		t.Fatal("hybrid planning injected hostile body")
	}
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandSetEmbargo, `{"target_player_id":"player-b","embargo":true}`)
	if len(s.Policy.Queue) != 0 || s.RetailRNG.Calls != calls || s.Units[0].Movement != movement || s.Units[0].Fuel != fuel {
		t.Fatal("WAIT consumed resource or phase")
	}
}
func TestNativeDiplomaticNuclearJournalActualLaunchBeforeOutcomeAndOwnerOnly(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
	s = followNativeResolverDestroyFixture(t, s)
	s = resolveNativeNuclearQueuedFixture(t, s)
	batch := takeAIObservationBatch(&s)
	if batch == nil {
		t.Fatal("missing accepted immutable journal")
	}
	launch, outcome := -1, -1
	for n, f := range batch.Diplomacy {
		if f.PlayerID != "player-a" {
			t.Fatal("own launch leaked")
		}
		if err := ValidateAIDiplomaticObservationV3(f, "player-a", 1); err != nil {
			t.Fatal(err)
		}
		if f.Native != nil && f.Native.NuclearLaunch != nil {
			launch = n
		}
		if f.Native != nil && f.Native.NuclearOutcome != nil {
			outcome = n
			if f.Native.NuclearOutcome.Status != "launched" {
				t.Fatal("actual body lost outcome")
			}
		}
	}
	if launch < 0 || outcome <= launch {
		t.Fatal("queue or final snapshot replaced actual launch callback order", batch.Diplomacy)
	}
}
func TestNativeDiplomaticNuclearMissingRealEndCallbacksRollBackWholeResolvedTrial(t *testing.T) {
	s := sourcePendingNuclearFixture(t, turns.ModeSimultaneous)
	s = followNativeResolverDestroyFixture(t, s)
	s = applyNativeResolverBodyFixture(t, s, "player-a", CommandRoundComplete, `{}`)
	before, _ := CanonicalStateJSON(s)
	sources := fixtureSources()
	_, _, _, err := ApplyContext(context.Background(), s, Command{SchemaVersion: CommandSchemaV1, ID: "finish", ActorPlayerID: "player-b", Type: CommandRoundComplete, Payload: []byte(`{}`)}, s.Rules, sources)
	if err != ErrNativeSourceTurnCallbacksUnavailable {
		t.Fatal("missing actual year handlers did not reject whole trial", err)
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("failed native end committed physical/RNG/ID prefix")
	}
}
