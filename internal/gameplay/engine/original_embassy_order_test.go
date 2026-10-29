package engine

import (
	"bytes"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func sharedNativeEmbassyState(t *testing.T, gold, price, move int) State {
	t.Helper()
	s := sharedNativePartyState(t, gold, 100)
	rt, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.Orders[0].ID = "ORDER_ESTABLISH_EMBASSY"
	rt.Orders[0].EventName = "EstablishEmbassyOrder"
	rt.Orders[0].Gold = price
	rt.Orders[0].Move = move
	rt.Orders[0].UnitPretest = []string{"EstablishEmbassy"}
	rt.OrderBindings = []rules.RuntimeOrderBinding{{Command: CommandEstablishEmbassy, OrderID: "ORDER_ESTABLISH_EMBASSY"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	s.Units[0].Effects = []Effect{{Kind: EffectSpecialEmbassy}}
	return s
}
func ordinaryEmbassyCommand(t *testing.T) Command {
	return Command{SchemaVersion: CommandSchemaV1, ID: "native-embassy", ActorPlayerID: "player-a", Type: CommandEstablishEmbassy, Payload: mustPayload(t, SpecialActionPayload{UnitID: "diplomat", CityID: "foreign"})}
}
func TestNativeEmbassyPaysItsDeclaredOrderOnceAndMarksReadinessInsteadOfFreeCallback(t *testing.T) {
	// AI-045: source callback forgot AddSpecialActionUsed; corrected native body
	// pays declared Move and sets actual used-special/FIRST_MOVE exactly once.
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			s := sharedNativeEmbassyState(t, 100, 40, 200)
			s.Players[0].Controller = controller
			next, _, _, err := Apply(s, ordinaryEmbassyCommand(t), s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if !HasEffectiveEmbassyWith(next, "player-a", "player-b") {
				t.Fatal("ordinary native embassy relation not established")
			}
			for _, n := range next.Nations {
				if n.ID == "nation-a" && n.Gold != 60 {
					t.Fatal("native embassy used another command's price or charged twice")
				}
			}
			if next.Units[0].Movement != 100 || !*next.Units[0].ActionState.UsedSpecial || *next.Units[0].FirstMove {
				t.Fatal("native embassy Move/used-special debit missing")
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			restarted, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := CanonicalStateJSON(restarted)
			if !bytes.Equal(raw, again) {
				t.Fatal("embassy ordinary state/relation lost after restart")
			}
			for _, r := range s.RNG {
				after, ok := next.RNGState(r.Domain)
				if !ok || after != r {
					t.Fatal("native embassy budget drew RNG")
				}
			}
		})
	}
}
func TestNativeEmbassyRejectsWarSpentUnknownAndUnfundedWithoutPartialEffects(t *testing.T) {
	for _, change := range []func(*State){func(s *State) { setWarState(s, "player-a", "player-b", true) }, func(s *State) { s.Nations[0].Gold = 39 }, func(s *State) {
		first := false
		s.Units[0].FirstMove = &first
		*s.Units[0].ActionState.UsedSpecial = true
	}, func(s *State) { first := false; s.Units[0].FirstMove = &first; s.Units[0].ActionState = nil }} {
		s := sharedNativeEmbassyState(t, 100, 40, 200)
		change(&s)
		before, _ := CanonicalStateJSON(s)
		if _, _, _, err := Apply(s, ordinaryEmbassyCommand(t), s.Rules, fixtureSources()); err == nil {
			t.Fatal("illegal native embassy succeeded")
		}
		after, _ := CanonicalStateJSON(s)
		if !bytes.Equal(before, after) {
			t.Fatal("rejected native embassy leaked gold/movement/relation")
		}
	}
}
func TestNativeEmbassyFirstMoveCanActAtZeroMPButLegacyEmbassyDoesNotMigrate(t *testing.T) {
	s := sharedNativeEmbassyState(t, 0, 0, 100)
	s.Units[0].Movement = 0
	next, _, _, err := Apply(s, ordinaryEmbassyCommand(t), s.Rules, fixtureSources())
	if err != nil || next.Units[0].Movement != 0 || !*next.Units[0].ActionState.UsedSpecial {
		t.Fatal("native first-move allowance ignored", err)
	}
	s = sharedNativeEmbassyState(t, 100, 40, 200)
	rt, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.OrderBindingsVersion = ""
	rt.OrderBindings = nil
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	next, _, _, err = Apply(s, ordinaryEmbassyCommand(t), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Units[0].Movement != 200 {
		t.Fatal("legacy embassy movement price silently migrated")
	}
	for _, n := range next.Nations {
		if n.ID == "nation-a" && n.Gold != 100 {
			t.Fatal("legacy free embassy gold silently migrated")
		}
	}
}
