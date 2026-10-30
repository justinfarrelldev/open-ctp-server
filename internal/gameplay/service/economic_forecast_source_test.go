package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func economicSourceFixture(t *testing.T) (engine.State, ai.ControllerIdentity) {
	t.Helper()
	state := controllerInputState(t)
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PopulationVersion = rules.SharedPopulationVersion
	runtime.Movement.Terrains = append(runtime.Movement.Terrains, rules.RuntimeTerrain{ID: "TERRAIN_ECON", Cost: 100, Domains: []string{engine.DomainLand}, Food: 4, Production: 2, Gold: 20, CityFood: 4, CityProduction: 2, CityGold: 20})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: set.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.AIControl.RulesHash = hash
	zero := 0
	state.Nations = []engine.Nation{{ID: "nation-a", Gold: 100, Workday: &zero, Wages: &zero, Rations: &zero}, {ID: "nation-b"}}
	state.Tiles = []engine.Tile{{ID: "home", Terrain: "TERRAIN_ECON", Open: true}, {ID: "worked", X: 1, Terrain: "TERRAIN_ECON", Open: true}, {ID: "hidden", X: 20, Terrain: "TERRAIN_ECON", Open: true}}
	state.Cities = []engine.City{{ID: "own-city", OwnerID: "account-7", TileID: "home", Population: 2, Specialists: map[string]int{"POP_SLAVE": 1}, WorkedTileIDs: []string{"worked"}}, {ID: "foreign-city", OwnerID: "account-8", TileID: "hidden", Population: 7}}
	return state, ai.ControllerIdentity{GameID: 44, PlayerID: "account-7", RulesHash: hash, AIHash: state.AIControl.CatalogHash}
}

// Read one authenticated immutable actor snapshot for the WHOLE source search,
// not a canonical DB decode / whole-map Inspector per candidate. Values here
// certify actual SHARED resource arithmetic, NOT native economic parity/cash.
func TestPreparedEconomicSourceOwnSnapshotNoRepeatedDatabaseRead(t *testing.T) {
	svc, mock := newMockService(t)
	state, identity := economicSourceFixture(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	source, err := NewAIGateway(svc).PrepareEconomicForecastSource(context.Background(), identity, state.Revision, state.Phase.Turn)
	if err != nil {
		t.Fatal(err)
	}
	request := engine.OwnEconomicForecastRequest{Version: engine.SharedEconomicForecastVersion, PlayerID: identity.PlayerID, RulesHash: identity.RulesHash, Revision: state.Revision, Turn: state.Phase.Turn, CityID: "own-city"}
	quote, err := source.EconomicForecast(context.Background(), identity, request)
	if err != nil || quote == nil || quote.CashAvailable || len(quote.Cities) != 1 || quote.Cities[0].ID != "own-city" || quote.Cities[0].ProducedFood != 8 || quote.Cities[0].GrossProduction != 4 || quote.Cities[0].NativeMetrics.Value != nil {
		t.Fatalf("own resource quote=%+v err=%v", quote, err)
	}
	original, _ := json.Marshal(quote)
	quote.Cities[0].ID = "tampered-result"
	quote.Cities[0].Specialists["POP_SLAVE"] = 999
	for n := 0; n < 25; n++ {
		again, err := source.EconomicForecast(context.Background(), identity, request)
		raw, _ := json.Marshal(again)
		if err != nil || !bytes.Equal(original, raw) || bytes.Contains(raw, []byte("foreign-city")) {
			t.Fatal("immutable prepared query changed/leaked", err)
		}
	}
	var workers sync.WaitGroup
	for n := 0; n < 8; n++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			again, err := source.EconomicForecast(context.Background(), identity, request)
			raw, _ := json.Marshal(again)
			if err != nil || !bytes.Equal(original, raw) {
				t.Errorf("concurrent prepared result changed: %v", err)
			}
		}()
	}
	workers.Wait()
	bad := identity
	bad.PlayerID = "account-8"
	if _, err := source.EconomicForecast(context.Background(), bad, request); err == nil {
		t.Fatal("prepared source rebound actor")
	}
	request.CityID = "foreign-city"
	if _, err := source.EconomicForecast(context.Background(), identity, request); err == nil {
		t.Fatal("prepared source quoted foreign city")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPreparedEconomicSourceCancelsBlockedSnapshotRead(t *testing.T) {
	svc, mock := newMockService(t)
	state, identity := economicSourceFixture(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillDelayFor(time.Second).WillReturnRows(aggregateRows(t, state))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	source, err := NewAIGateway(svc).PrepareEconomicForecastSource(ctx, identity, state.Revision, state.Phase.Turn)
	if !errors.Is(err, context.DeadlineExceeded) || source != nil {
		t.Fatalf("canceled source=%v err=%v", source, err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("snapshot DB read ignored cancellation for %v", elapsed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPreparedEconomicSourceRejectsWrongIdentityAndStaleSnapshot(t *testing.T) {
	for _, kind := range []string{"human", "inactive", "no-policy", "wrong-catalog", "wrong-rules", "wrong-game", "terminal", "revision", "turn"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state, identity := economicSourceFixture(t)
			revision, turn := state.Revision, state.Phase.Turn
			switch kind {
			case "human":
				state.Players[0].Controller = engine.ControllerHuman
				state.AIControl.Players = state.AIControl.Players[1:]
			case "inactive":
				state.Players[0].Lifecycle = engine.PlayerLeft
				state.AIControl.Players = state.AIControl.Players[1:]
			case "no-policy":
				state.AIControl = nil
			case "wrong-catalog":
				identity.AIHash = "wrong"
			case "wrong-rules":
				identity.RulesHash = "wrong"
			case "wrong-game":
				state.AIControl.GameID++
			case "terminal":
				state.Terminal = engine.TerminalState{Ended: true, Reason: "owner_ended", WinningPlayerID: identity.PlayerID}
				state.Phase.ResolutionLocked = true
				state.AIControl.Players = nil
			case "revision":
				revision++
			case "turn":
				turn++
			}
			mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
			if source, err := NewAIGateway(svc).PrepareEconomicForecastSource(context.Background(), identity, revision, turn); err == nil || source != nil {
				t.Fatal("foreign/stale preparation admitted")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
