package engine

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"path/filepath"
	"testing"
)

func ownerProductionState(t *testing.T) State {
	t.Helper()
	s := runtimeStartedState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	r.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	r.Movement.Configured = true
	r.Movement.Terrains = []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 1, Domains: []string{DomainLand}}, {ID: TerrainForest, Cost: 1, Domains: []string{DomainLand}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Nations[0].Gold = 1000
	s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: s.Tiles[0].ID, Population: 1, StoredProduction: 4, Queue: []ProductionItem{{ID: r.Units[0].ID, Kind: ProductionUnit, Cost: 10}}}, {ID: "other", OwnerID: "player-b", TileID: s.Tiles[1].ID, Population: 1, StoredFood: 100}}
	return s
}
func TestOwnerProductionRequiresExplicitClockAndCannotActivateOverNativeCallbacks(t *testing.T) {
	s := ownerProductionState(t)
	s.Phase.ModeVersion = ""
	if err := ValidateState(s); err == nil {
		t.Fatal("owner production selected without explicit policy clock")
	}
	native, _ := nativeWorldHistoryState(t)
	r, err := runtimeRulesForState(native)
	if err != nil {
		t.Fatal(err)
	}
	r.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err == nil {
		_, err = rules.CompileRuntime(raw, hash)
	}
	if err == nil {
		t.Fatal("legacy owner cadence substituted for genuine native callbacks")
	}
}

func TestOwnerRushRawMarkerCannotBeNullAliasedOrOverwritten(t *testing.T) {
	s := ownerProductionState(t)
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "pay", ActorPlayerID: "player-a", Type: CommandRushBuy, Payload: json.RawMessage(`{"city_id":"home"}`)}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].PaidRush == nil {
		t.Fatal("payment did not retain its owner/front receipt")
	}
	p, _ := json.Marshal(next.Cities[0].PaidRush)
	for _, bad := range [][]byte{bytes.Replace(raw, p, []byte(`null`), 1), bytes.Replace(raw, []byte(`"paid_rush":`), []byte(`"Paid_Rush":`), 1), bytes.Replace(raw, append([]byte(`"paid_rush":`), p...), append(append([]byte(`"paid_rush":`), p...), []byte(`,"paid_rush":null`)...), 1), append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"cities":[]}`)...)} {
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("paid authority silently dropped by raw marker", string(bad))
		}
	}
}

func ownerProductionApply(t *testing.T, s State, actor, id, kind string, payload json.RawMessage) State {
	t.Helper()
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: actor, Type: kind, Payload: payload}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(kind, err)
	}
	return next
}
func TestOwnerProductionActualSequentialEndFundsThenNextBeginCompletes(t *testing.T) {
	s := ownerProductionState(t)
	s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	s = ownerProductionApply(t, s, "player-a", "end-a", CommandPass, json.RawMessage(`{}`))
	if s.Cities[0].PaidRush != nil || s.Cities[0].StoredProduction != 10 || len(s.Units) != 0 {
		t.Fatal("owner end did not fund exact front without spawning early", s.Cities[0], s.Units)
	}
	s = ownerProductionApply(t, s, "player-b", "end-b", CommandPass, json.RawMessage(`{}`))
	if len(s.Units) != 1 || s.Units[0].OwnerID != "player-a" || s.Units[0].TileID != s.Cities[0].TileID {
		t.Fatal("next legitimate owner begin did not create purchased unit", s.Cities[0], s.Units)
	}
}

func TestOwnerProductionFourModesPayEndBeginAreDistinct(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			s := ownerProductionState(t)
			s.Phase.Mode = mode
			s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
			kind := CommandRoundComplete
			if mode == "sequential" {
				kind = CommandPass
			}
			s = ownerProductionApply(t, s, "player-a", "end-a", kind, json.RawMessage(`{}`))
			if len(s.Units) != 0 {
				t.Fatal("purchase completed before legitimate next owner begin")
			}
			if mode == "sequential" || mode == "long_turn" {
				if s.Cities[0].PaidRush != nil || s.Cities[0].StoredProduction != 10 {
					t.Fatal("owner end failed funding")
				}
			} else if s.Cities[0].PaidRush == nil || s.Cities[0].StoredProduction != 4 {
				t.Fatal("partial planning closeout funded purchase too soon")
			}
			s = ownerProductionApply(t, s, "player-b", "end-b", kind, json.RawMessage(`{}`))
			if len(s.Units) != 1 || s.Units[0].OwnerID != "player-a" || s.Cities[0].PaidRush != nil {
				t.Fatal("next real owner begin did not complete funded purchase", s.Cities[0], s.Units)
			}
		})
	}
}

func TestRushQuoteUsesSameAdjustedUnitPriceAsActualDebit(t *testing.T) {
	db, err := rules.LoadRetailRulesFromDirectory(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	r := rules.ProjectRetailRuntime(db)
	d := r.DifficultyEffects()
	if d == nil {
		t.Fatal("missing selected difficulty")
	}
	d.ControllerPolicy = ""
	for n := range d.Production {
		d.Production[n] = rules.DifficultyAIBand{MinBehind: .5, MaxBehind: .5, MinAhead: .5, MaxAhead: .5}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s := runtimeStartedState(t)
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Players[0].Controller = ControllerAI
	s.Nations[0].Gold = 1000
	s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: s.Tiles[0].ID, Population: 1, Queue: []ProductionItem{{ID: r.Units[0].ID, Kind: ProductionUnit, Cost: 100}}}}
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	quote := inspector.RushBuy("home", "player-a")
	if quote == nil || quote.Cost == nil || *quote.Cost != 100 {
		t.Fatal("quote used base price instead of actual adjusted price", quote)
	}
	next := ownerProductionApply(t, s, "player-a", "rush", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	if s.Nations[0].Gold-next.Nations[0].Gold != *quote.Cost {
		t.Fatal("quote/debit mismatch")
	}
	for n := range d.Production {
		d.Production[n] = rules.DifficultyAIBand{MinBehind: 2, MaxBehind: 2, MinAhead: 2, MaxAhead: 2}
	}
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Cities[0].Queue[0].Cost = math.MaxInt
	inspector, err = NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	quote = inspector.RushBuy("home", "player-a")
	if quote == nil || quote.Status != "unavailable" || quote.Cost != nil {
		t.Fatal("overflowing adjusted cost became cheap purchase", quote)
	}
	if _, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "overflow", ActorPlayerID: "player-a", Type: CommandRushBuy, Payload: json.RawMessage(`{"city_id":"home"}`)}, s.Rules, fixtureSources()); err == nil {
		t.Fatal("overflowing execution price admitted cheap purchase")
	}
}

func TestOwnerPaidPurchaseCannotTransferToCapturingOwner(t *testing.T) {
	s := ownerProductionState(t)
	s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	gold := s.Nations[0].Gold
	if _, err := captureCityAt(&s, "player-b", s.Cities[0].TileID); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].PaidRush != nil || s.Nations[0].Gold != gold || s.Cities[0].StoredProduction != 4 {
		t.Fatal("captured city inherited another owner's paid future work or minted refund", s.Cities[0])
	}
	if err := ValidateState(s); err != nil {
		t.Fatal(err)
	}
}

func TestOwnerBeginResetsOnlyEnteringOwnersMovement(t *testing.T) {
	s := ownerProductionState(t)
	s.Units = []Unit{{ID: "spent-a", OwnerID: "player-a", TypeID: "UNIT_SYNTHETIC", TileID: s.Tiles[0].ID, Domain: DomainLand, Health: 10, MaxHealth: 10, MaxMovement: 2}, {ID: "spent-b", OwnerID: "player-b", TypeID: "UNIT_SYNTHETIC", TileID: s.Tiles[1].ID, Domain: DomainLand, Health: 10, MaxHealth: 10, MaxMovement: 2}}
	s = ownerProductionApply(t, s, "player-a", "end-a", CommandPass, json.RawMessage(`{}`))
	a, _ := unitByID(s, "spent-a")
	b, _ := unitByID(s, "spent-b")
	if a.Movement != 0 || b.Movement != 2 {
		t.Fatal("owner begin reused global reset instead of entering actor", a.Movement, b.Movement)
	}
}

func ownerProductionAttacker(s *State) {
	s.Units = append(s.Units, Unit{ID: "attacker-b", TypeID: "UNIT_SYNTHETIC", OwnerID: "player-b", TileID: s.Tiles[1].ID, Domain: DomainLand, Attack: 100, Defense: 4, Strength: 4, Armor: 2, Firepower: 1, Health: 10, MaxHealth: 10, Movement: 2, MaxMovement: 2, VisibilityRange: 2})
}
func TestOwnerRushAttackBeforeAndAfterRealOwnerBegin(t *testing.T) {
	for _, after := range []bool{false, true} {
		t.Run(map[bool]string{false: "before-begin-empty-capture", true: "after-begin-real-defender"}[after], func(t *testing.T) {
			s := ownerProductionState(t)
			ownerProductionAttacker(&s)
			s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
			s = ownerProductionApply(t, s, "player-a", "end-a", CommandPass, json.RawMessage(`{}`))
			if after {
				s = ownerProductionApply(t, s, "player-b", "end-b", CommandPass, json.RawMessage(`{}`))
				s = ownerProductionApply(t, s, "player-a", "end-a-again", CommandPass, json.RawMessage(`{}`))
			}
			next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "hostile-move", ActorPlayerID: "player-b", Type: CommandMoveUnit, Payload: json.RawMessage(`{"unit_id":"attacker-b","path":["tile-a"]}`)}, s.Rules, fixtureSources())
			if !after {
				if err != nil {
					t.Fatal("premature defender blocked attack before owner begin", err)
				}
				city, _ := cityByID(next, "home")
				if city.OwnerID != "player-b" {
					t.Fatal("empty hostile entry did not capture city")
				}
				return
			}
			if err == nil {
				t.Fatal("completed defender was hidden from ordinary entry")
			}
			var defender string
			for index := range s.Units {
				u := &s.Units[index]
				if u.OwnerID == "player-a" && u.TileID == "tile-a" {
					defender = u.ID
					u.ArmyID = "defenders"
				} else if u.ID == "attacker-b" {
					u.ArmyID = "attackers"
				}
			}
			if defender == "" {
				t.Fatal("owner begin did not build a defender")
			}
			s.Armies = []Army{{ID: "attackers", OwnerID: "player-b", UnitIDs: []string{"attacker-b"}}, {ID: "defenders", OwnerID: "player-a", UnitIDs: []string{defender}}}
			_, events, result, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "hostile-battle", ActorPlayerID: "player-b", Type: CommandCombat, Payload: json.RawMessage(`{"attacker_army_id":"attackers","defender_army_id":"defenders"}`)}, s.Rules, fixtureSources())
			if err != nil || len(events) == 0 || result.Combat == nil {
				t.Fatal("legitimate purchased defender did not participate in ordinary combat", err, result)
			}
		})
	}
}
func TestOwnerRushRetainedHostileMoveRunsBeforeDefendersNextBegin(t *testing.T) {
	s := ownerProductionState(t)
	ownerProductionAttacker(&s)
	s.Phase.ActivePlayerIndex = 1
	s.Units[0].Movement = 0
	s = ownerProductionApply(t, s, "player-b", "retain", CommandSetMovementOrder, json.RawMessage(`{"unit_id":"attacker-b","target_x":0,"target_y":0}`))
	if len(s.MovementOrders) != 1 {
		t.Fatal("ordinary spent-unit intent not retained")
	}
	s = ownerProductionApply(t, s, "player-b", "end-b", CommandPass, json.RawMessage(`{}`))
	city, _ := cityByID(s, "home")
	if city.OwnerID != "player-a" || len(s.MovementOrders) != 1 {
		t.Fatal("foreign retained move ran at wrong owner's begin")
	}
	s = ownerProductionApply(t, s, "player-a", "rush-under-threat", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	s = ownerProductionApply(t, s, "player-a", "end-a", CommandPass, json.RawMessage(`{}`))
	city, _ = cityByID(s, "home")
	if city.OwnerID != "player-b" || len(s.Units) != 1 || len(s.MovementOrders) != 0 {
		t.Fatal("retained attacker encountered prematurely purchased defender or failed to capture", city, s.Units, s.MovementOrders)
	}
}

func TestOwnerPaidZeroProductionForecastWaitsForBeginNotForever(t *testing.T) {
	s := ownerProductionState(t)
	percent := 100
	s.Nations[0].PublicWorksPercent = &percent
	s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast := inspector.Production("home", "player-a")
	if forecast == nil || forecast.Status != "awaiting-owner-begin" || forecast.Turns == nil || *forecast.Turns != 1 || forecast.Rate == nil || *forecast.Rate != 0 {
		t.Fatal("paid full-cost funding confused with zero ordinary production", forecast)
	}
	s = ownerProductionApply(t, s, "player-a", "end-a", CommandPass, json.RawMessage(`{}`))
	inspector, err = NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast = inspector.Production("home", "player-a")
	if forecast.Turns == nil || *forecast.Turns != 1 || forecast.Status != "awaiting-owner-begin" {
		t.Fatal("funded stock falsely advertised an already created defender", forecast)
	}
	blocked := s
	blocked.Cities = append([]City(nil), s.Cities...)
	blocked.Cities[0].Effects = []Effect{{ID: "court", Kind: EffectInjunction}}
	inspector, err = NewInspector(blocked)
	if err != nil {
		t.Fatal(err)
	}
	if f := inspector.Production("home", "player-a"); f.Status != "stalled" || f.Turns != nil {
		t.Fatal("funded but enjoined production advertised as completed", f)
	}
	s = ownerProductionApply(t, s, "player-b", "end-b", CommandPass, json.RawMessage(`{}`))
	if len(s.Units) != 1 || s.Units[0].OwnerID != "player-a" {
		t.Fatal("zero net production incorrectly prevented paid completion")
	}
}

func TestOwnerPaidHeadLockedButTailRemainsEditable(t *testing.T) {
	s := ownerProductionState(t)
	s.Cities[0].Queue = append(s.Cities[0].Queue, s.Cities[0].Queue[0])
	s = ownerProductionApply(t, s, "player-a", "pay", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	before, _ := CanonicalStateJSON(s)
	raw, _ := json.Marshal(CancelProductionPayload{CityID: "home", EntryID: s.Cities[0].Queue[0].EntryID})
	if _, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "remove-paid", ActorPlayerID: "player-a", Type: CommandCancelProduction, Payload: raw}, s.Rules, fixtureSources()); err == nil {
		t.Fatal("paid front removed without settling purchase")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("rejected head removal mutated payment/stock")
	}
	raw, _ = json.Marshal(CancelProductionPayload{CityID: "home", EntryID: s.Cities[0].Queue[1].EntryID})
	next := ownerProductionApply(t, s, "player-a", "remove-tail", CommandCancelProduction, raw)
	if len(next.Cities[0].Queue) != 1 || next.Cities[0].PaidRush == nil || next.Nations[0].Gold != s.Nations[0].Gold {
		t.Fatal("paid front locked unrelated tail or changed charge")
	}
}

func TestOwnerProductionGlobalRoundDoesNotRunOwnerBegin(t *testing.T) {
	s := ownerProductionState(t)
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "pay", ActorPlayerID: "player-a", Type: CommandRushBuy, Payload: json.RawMessage(`{"city_id":"home"}`)}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	oldUnits := len(next.Units)
	round, err := RecalculateRound(next)
	if err != nil {
		t.Fatal(err)
	}
	if len(round.Units) != oldUnits || round.Cities[0].StoredProduction != 4 || round.Cities[0].PaidRush == nil {
		t.Fatal("global annual work substituted for owner end/begin", round.Cities[0])
	}
}

func TestOwnerRushPaymentDoesNotFundStockOrCreateDefender(t *testing.T) {
	s := ownerProductionState(t)
	before := len(s.Units)
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "purchase", ActorPlayerID: "player-a", Type: CommandRushBuy, Payload: json.RawMessage(`{"city_id":"home"}`)}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 4 || len(next.Units) != before || next.Nations[0].Gold >= 1000 {
		t.Fatal("payment created stock/defender instead of paid owner-end intent", next.Cities[0], next.Nations[0].Gold)
	}
	inspector, err := NewInspector(next)
	if err != nil {
		t.Fatal(err)
	}
	quote := inspector.RushBuy("home", "player-a")
	if quote == nil || quote.Status != "paid" || quote.Cost != nil {
		t.Fatal("already paid purchase was offered for payment again", quote)
	}
	if _, _, _, err := Apply(next, Command{SchemaVersion: CommandSchemaV1, ID: "duplicate", ActorPlayerID: "player-a", Type: CommandRushBuy, Payload: json.RawMessage(`{"city_id":"home"}`)}, next.Rules, fixtureSources()); err == nil {
		t.Fatal("paid front charged twice")
	}
}
