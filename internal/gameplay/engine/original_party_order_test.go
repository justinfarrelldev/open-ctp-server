package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func sharedNativePartyState(t *testing.T, gold, move int) State {
	t.Helper()
	s := runtimeStartedState(t)
	rt := pinNativeActionTracking(t, &s)
	distance := 1
	rt.OrderSchemaVersion = rules.OriginalOrderSchemaVersion
	rt.Orders = []rules.RuntimeOrderDefinition{{ID: "ORDER_THROW_PARTY", SourceIndex: 0, EventName: "ThrowPartyOrder", Gold: 500, Move: move, Range: &distance, UnitPretest: []string{"ThrowParty"}, TargetPretest: []string{"EnemyCity"}}}
	rt.OrderBindingsVersion = rules.OriginalOrderBindingsVersion
	rt.OrderBindings = []rules.RuntimeOrderBinding{{Command: CommandThrowParty, OrderID: "ORDER_THROW_PARTY"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	s.Nations[0].Gold = gold
	s.Cities = []City{{ID: "foreign", OwnerID: "player-b", TileID: "tile-b"}}
	s.Units = []Unit{{ID: "diplomat", OwnerID: "player-a", TileID: "tile-a", Movement: 300, FirstMove: NewFirstMove(&rt), ActionState: NewUnitActionState(&rt), Effects: []Effect{{Kind: EffectThrowParty}}}}
	return s
}
func ordinaryPartyCommand(t *testing.T) Command {
	return Command{SchemaVersion: CommandSchemaV1, ID: "native-flat-party", ActorPlayerID: "player-a", Type: CommandThrowParty, Payload: mustPayload(t, SpecialActionPayload{UnitID: "diplomat", CityID: "foreign"})}
}
func TestSharedNativePartyChargesOnePinnedFlatFeeForBothControllersAcrossRestart(t *testing.T) {
	// AI-043: source checks500 twice then requests two500 charges. Chosen safe
	// native profile pays the ONE declared flat500 price, not100 legacy or1000.
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, gold := range []int{500, 1000} {
			t.Run(fmt.Sprintf("%s/%d", controller, gold), func(t *testing.T) {
				s := sharedNativePartyState(t, gold, 100)
				s.Players[0].Controller = controller
				next, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
				for _, n := range next.Nations {
					if n.ID == "nation-a" && n.Gold != gold-500 {
						t.Fatalf("native flat party balance=%d want %d", n.Gold, gold-500)
					}
				}
				if next.Units[0].Movement != 200 || !*next.Units[0].ActionState.UsedSpecial || *next.Units[0].FirstMove {
					t.Fatal("native actual move/used-special state not charged")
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
					t.Fatal("native single-payment party lost deterministic restart")
				}
				for _, before := range s.RNG {
					after, ok := next.RNGState(before.Domain)
					if !ok || after != before {
						t.Fatal("native order billing consumed extra RNG")
					}
				}
			})
		}
	}
}
func TestSharedNativePartyRejectsUnfundedOrSpentActorWithoutPartialGoldMoveOrEffects(t *testing.T) {
	for _, change := range []func(*State){func(s *State) { s.Nations[0].Gold = 499 }, func(s *State) {
		spent := false
		s.Units[0].FirstMove = &spent
		*s.Units[0].ActionState.UsedSpecial = true
	}, func(s *State) { spent := false; s.Units[0].FirstMove = &spent; *s.Units[0].ActionState.Fought = true }, func(s *State) { spent := false; s.Units[0].FirstMove = &spent; s.Units[0].ActionState = nil }, func(s *State) {
		s.Units[0].Effects = append(s.Units[0].Effects, Effect{Kind: EffectNoFuelThenCrash})
		s.Units[0].Fuel = 100
		s.Units[0].MaxFuel = 100
	}} {
		s := sharedNativePartyState(t, 500, 100)
		change(&s)
		before, _ := CanonicalStateJSON(s)
		if _, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources()); err == nil {
			t.Fatal("unfunded/spent/unsupported native party actor accepted")
		}
		after, _ := CanonicalStateJSON(s)
		if !bytes.Equal(before, after) {
			t.Fatal("rejected native ordinary payment leaked partial effects")
		}
	}
}
func TestNativePartyReadinessThresholdIsNotOrderMovePriceAndFirstMoveClamps(t *testing.T) {
	for _, first := range []bool{false, true} {
		s := sharedNativePartyState(t, 500, 200)
		s.Units[0].FirstMove = &first
		if first {
			s.Units[0].Movement = 0
			*s.Units[0].ActionState.UsedSpecial = true
			*s.Units[0].ActionState.Fought = true
		} else {
			s.Units[0].Movement = 150
		}
		next, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if next.Units[0].Movement != 0 || *next.Units[0].FirstMove {
			t.Fatal("source first-move/current-threshold gate and clamped order-price deduction conflated")
		}
	}
}
func TestLegacyPartyPricesRemainUnchangedWithoutExplicitSharedBinding(t *testing.T) {
	s := sharedNativePartyState(t, 500, 100)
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
	next, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range next.Nations {
		if n.ID == "nation-a" && n.Gold != 400 {
			t.Fatal("legacy party price silently migrated")
		}
	}
	var saved map[string]any
	_ = json.Unmarshal(raw, &saved)
	if _, present := saved["order_bindings"]; present {
		t.Fatal("legacy native-order metadata absence lost")
	}
}
