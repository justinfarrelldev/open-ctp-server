package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeNuclearState(t *testing.T) State {
	t.Helper()
	s := sharedNativePartyState(t, 1000, 100)
	var rt rules.RuntimeRules
	if err := json.Unmarshal(s.Rules.Definitions, &rt); err != nil {
		t.Fatal(err)
	}
	rt.OrderBindingsVersion = ""
	rt.OrderBindings = nil
	rt.Orders = []rules.RuntimeOrderDefinition{{ID: "ORDER_MOVE", SourceIndex: 0, Gold: 0, Move: 100, UnitPretest: []string{"None"}, TargetPretest: []string{"MovePosition"}}}
	rt.NativeNuclearAttack = &rules.RuntimeNativeNuclearAttack{Version: rules.NativeNuclearAttackVersion, ConstSourceSHA256: strings.Repeat("a", 64), NonSpaceFuelCost: 100}
	rt.Movement = rules.RuntimeMovement{Configured: true, OpenAccess: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainAir, DomainLand}}}}
	rt.Units = []rules.RuntimeUnitDefinition{{ID: "MISSILE", Domain: DomainAir, Movement: 1000, Health: 10, MaxFuel: 1000, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveAir, Sizes: rules.NativeSizeSmall}, OrderAbilities: &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanNukeCity"}}, Effects: []rules.RuntimeStarterEffect{{Kind: EffectNuclearAttack}, {Kind: EffectNoFuelThenCrash}, {Kind: EffectCantCaptureCity}, {Kind: EffectIgnoreZOC}}}}
	rt.Production = []rules.RuntimeProduction{{ID: "MISSILE", Kind: "unit", Cost: 10}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.Tiles = nil
	for x := 0; x <= 6; x++ {
		s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprintf("t%d", x), X: x, Terrain: TerrainPlains, Open: true})
	}
	s.Cities = []City{{ID: "target", OwnerID: "player-b", TileID: "t2", Population: 10}}
	s.Units = []Unit{{ID: "weapon", TypeID: "MISSILE", OwnerID: "player-a", TileID: "t0", Domain: DomainAir, Movement: 300, MaxMovement: 1000, Health: 10, MaxHealth: 10, Fuel: 300, MaxFuel: 1000, VisibilityRange: 10, FirstMove: NewFirstMove(&rt), ActionState: NewUnitActionState(&rt), Effects: []Effect{{Kind: EffectNuclearAttack}, {Kind: EffectNoFuelThenCrash}, {Kind: EffectCantCaptureCity}, {Kind: EffectIgnoreZOC}}}}
	return s
}
func nativeNuclearRequest() NativeNuclearAttackRequest {
	return NativeNuclearAttackRequest{UnitID: "weapon", TargetCityID: "target", TargetTileID: "t2"}
}
func TestNativeNuclearPreflightIsPureExactAndDoesNotQuoteHiddenProtection(t *testing.T) {
	s := nativeNuclearState(t)
	before, _ := CanonicalStateJSON(s)
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", nativeNuclearRequest()); err != nil {
		t.Fatal(err)
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("pure preflight changed mechanics/RNG")
	}
	s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", nativeNuclearRequest()); err != nil {
		t.Fatal("private immunity became free target chooser probe", err)
	}
	for _, change := range []func(*State, *NativeNuclearAttackRequest){func(s *State, r *NativeNuclearAttackRequest) { r.TargetCityID = "borrowed-city" }, func(s *State, r *NativeNuclearAttackRequest) { s.Units[0].Movement = 100 }, func(s *State, r *NativeNuclearAttackRequest) { s.Units[0].Fuel = 199 }, func(s *State, r *NativeNuclearAttackRequest) { s.Units[0].TransportID = "carrier" }, func(s *State, r *NativeNuclearAttackRequest) {
		s.Cities[0].TileID = "t5"
		r.TargetTileID = "t5"
		s.Units[0].Movement = 1000
		s.Units[0].Fuel = 1000
	}} {
		state := nativeNuclearState(t)
		request := nativeNuclearRequest()
		change(&state, &request)
		if err := PreflightNativeNuclearAttack(context.Background(), state, "player-a", request); err == nil {
			t.Fatal("native target/range/actualMPfuel/cargo bound escaped")
		}
	}
}
func TestNativeNuclearOrdinaryBodyUsesActualFlightAndConsumesOnlyActualWeapon(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, protected := range []bool{false, true} {
			s := nativeNuclearState(t)
			for i := range s.Players {
				if s.Players[i].ID == "player-a" {
					s.Players[i].Controller = controller
				}
			}
			escort := s.Units[0]
			escort.ID = "witness"
			escort.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
			s.Units[0].ArmyID = "flight"
			escort.ArmyID = "flight"
			s.Units = append(s.Units, escort)
			s.Armies = []Army{{ID: "flight", OwnerID: "player-a", UnitIDs: []string{"weapon", "witness"}}}
			if protected {
				s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
			}
			body, _ := json.Marshal(nativeNuclearRequest())
			next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "actual-native-flight", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: body}, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			witness, ok := unitByID(next, "witness")
			if protected && (!ok || witness.TileID != "t1" || witness.Movement != 200 || witness.Fuel != 200) {
				t.Fatal("instant strike/borrowed movement or fuel, not ordinary physical approach", witness)
			}
			if _, ok := unitByID(next, "weapon"); ok {
				t.Fatal("actual weapon not consumed")
			}
			want := EventNuclearAttack
			if protected {
				want = EventNuclearAttackFailed
				if next.Cities[0].Population != 10 {
					t.Fatal("protected accepted fizzle mutated target")
				}
			}
			if len(events) != 1 || events[0].Type != want {
				t.Fatal("actual attempt outcome not retained", events)
			}
			raw, _ := CanonicalStateJSON(next)
			if _, err := DecodeCanonicalStateJSON(raw); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestNativeNuclearQueuedIntentAndRejectedStaleBodyNeverPreexecute(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		s := nativeNuclearState(t)
		s.Phase.Mode = mode
		body, _ := json.Marshal(nativeNuclearRequest())
		beforeRNG := append([]RNGDomainState(nil), s.RNG...)
		next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "native-intent", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: body}, s.Rules, fixtureSources())
		if mode == "hybrid" {
			if err == nil {
				t.Fatal("hybrid management intent became immediate/queued hostile execution")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		weapon, exists := unitByID(next, "weapon")
		if !exists || weapon.TileID != "t0" || weapon.Movement != 300 || weapon.Fuel != 300 || next.Cities[0].Population != 10 || len(next.Policy.Queue) != 1 {
			t.Fatal("queued intent preexecuted a physical strike")
		}
		for _, before := range beforeRNG {
			after, known := next.RNGState(before.Domain)
			if !known || before != after {
				t.Fatal("queue preflight consumed RNG")
			}
		}
		for _, event := range events {
			if event.AIObservations != nil && len(event.AIObservations.PhysicalBodies) > 0 {
				t.Fatal("queued intent recorded past assignment/execution")
			}
		}
	}
	s := nativeNuclearState(t)
	request := nativeNuclearRequest()
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", request); err != nil {
		t.Fatal(err)
	}
	s.Units[0].Movement = 0
	spent := false
	s.Units[0].FirstMove = &spent
	before, _ := CanonicalStateJSON(s)
	body, _ := json.Marshal(request)
	if _, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "stale-native", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: body}, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("old preflight granted later physical authority")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("stale physical rejection changed resources/RNG")
	}
}
func TestNativeNuclearActualBodyHistoryRetainsExactCityIntentNotLegacyIgnoredFields(t *testing.T) {
	s := nativeNuclearState(t)
	s.AIControl = physicalBodyFixture(t).AIControl
	s.AIControl.RulesHash = s.Rules.ContentHash
	for i := range s.Players {
		if s.Players[i].ID == "player-a" {
			s.Players[i].Controller = ControllerAI
		}
	}
	s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
	body, _ := json.Marshal(nativeNuclearRequest())
	_, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "exact-city-fizzle", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: body}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.ExecutionVersion != rules.NativeNuclearAttackVersion || !bytes.Contains(fact.CommandPayload, []byte(`"target_city_id":"target"`)) || !reflect.DeepEqual(fact.RemovedOwnUnitIDs, []string{"weapon"}) || fact.EventType != EventNuclearAttackFailed {
		t.Fatal("actual native intent/fizzle/consumption provenance lost", fact)
	}
	legacy, _, err := NormalizePhysicalCommandRequest(CommandNuclearAttack, body)
	if err != nil || bytes.Contains(legacy, []byte("target_city_id")) {
		t.Fatal("new native field silently became legacy semantic field")
	}
}

func TestNativeNuclearHybridManagementIntentWaitsForActualOwnerConflict(t *testing.T) {
	s := nativeNuclearState(t)
	s.Phase.Mode = "hybrid"
	s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
	request := nativeNuclearRequest()
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", request); err != nil {
		t.Fatal("open management intent not admissible", err)
	}
	apply := func(id, actor, kind, payload string) {
		t.Helper()
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: actor, Type: kind, Payload: []byte(payload)}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(kind, err)
		}
		s = next
	}
	apply("declare", "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	apply("close-a", "player-a", CommandRoundComplete, `{}`)
	apply("close-b", "player-b", CommandRoundComplete, `{}`)
	if s.Policy.Stage != "conflict" {
		t.Fatal("test did not enter real ordinary conflict", s.Policy.Stage)
	}
	actor := s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex]
	if actor != "player-a" {
		t.Fatal("test owner not current conflict actor", actor)
	}
	body, _ := json.Marshal(request)
	next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "actual-conflict-flight", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: body}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := unitByID(next, "weapon"); exists || events[0].Type != EventNuclearAttackFailed {
		t.Fatal("actual conflict did not execute exact accepted fizzle")
	}
}

func TestNativeNuclearFuelRawNonSpaceCostIsOncePerPhysicalStepNotMovementScaled(t *testing.T) {
	unit := Unit{MaxFuel: 1000, Fuel: 300, Effects: []Effect{{Kind: EffectNoFuelThenCrash}}}
	profile := &rules.RuntimeNativeNuclearAttack{NonSpaceFuelCost: 100}
	for _, movementCost := range []int{0, 50, 100, 200} {
		remaining, allowed := nativeNuclearFuelRemaining(unit, profile, movementCost)
		if !allowed || remaining != 200 {
			t.Fatalf("source DeductMoveCost fuel rawonce for MP%d: remaining%d allowed%v", movementCost, remaining, allowed)
		}
	}
	legacy, allowed := nativeNuclearFuelRemaining(unit, nil, 200)
	if !allowed || legacy != 100 {
		t.Fatal("legacy fuel semantics silently migrated")
	}
}

func TestNativeNuclearFuelCrashCapabilityNeverBecomesUnlimitedAtGeneratedMaxFuelZero(t *testing.T) {
	unit := Unit{MaxFuel: 0, Fuel: 0, Effects: []Effect{{Kind: EffectNoFuelThenCrash}}}
	if _, allowed := nativeNuclearFuelRemaining(unit, &rules.RuntimeNativeNuclearAttack{NonSpaceFuelCost: 100}, 100); allowed {
		t.Fatal("NoFuelThenCrash generated MaxFuel0 became an unlimited native flight grant")
	}
}

func TestNativeNuclearResolvedFuelCheckpointAcceptsActualEscortCrashWithoutLivingExemption(t *testing.T) {
	s := nativeNuclearState(t)
	escort := s.Units[0]
	escort.ID = "escort"
	escort.Fuel = 100
	escort.ArmyID = "flight"
	s.Units[0].ArmyID = "flight"
	s.Units = append(s.Units, escort)
	s.Armies = []Army{{ID: "flight", OwnerID: "player-a", UnitIDs: []string{"weapon", "escort"}}}
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", nativeNuclearRequest()); err != nil {
		t.Fatal("ordinary shared fuel crash is now implemented", err)
	}
}
