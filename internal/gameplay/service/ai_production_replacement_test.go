package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func replacementQueryState(t *testing.T) engine.State {
	t.Helper()
	state := controllerInputState(t)
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "candidate", Domain: engine.DomainLand, Movement: 1, Health: 1, ProductionCost: 7}}, Production: []rules.RuntimeProduction{{ID: "candidate", Kind: engine.ProductionUnit, Cost: 7}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl.RulesHash = hash
	state.Revision = 2
	state.EventSequence = 2
	state.Tiles = []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}, {ID: "foreign", X: 20, Terrain: engine.TerrainPlains, Open: true}}
	state.Nations = []engine.Nation{{ID: "nation-a"}, {ID: "nation-b"}}
	state.Cities = []engine.City{{ID: "own-city", OwnerID: "account-7", TileID: "home", Population: 1}, {ID: "FOREIGN_CITY", OwnerID: "account-8", TileID: "foreign", Population: 1, Queue: []engine.ProductionItem{{ID: "FOREIGN_QUEUE_CANARY", Kind: engine.ProductionUnit, Cost: 3}}}}
	for i := 0; i < engine.MaxProductionQueueEntries; i++ {
		state.Cities[0].Queue = append(state.Cities[0].Queue, engine.ProductionItem{ID: "candidate", Kind: engine.ProductionUnit, Cost: 7})
	}
	return state
}
func TestAIReplacementQueryIsExactSnapshotOwnerOnlyBoundedAndNotAppendAuthority(t *testing.T) {
	ctx := context.Background()
	state := replacementQueryState(t)
	svc, mock := newMockService(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	quote, err := NewAIGateway(svc).GovernorProductionReplacement(ctx, 44, "account-7", "own-city", state.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if quote.Identity.GameID != 44 || quote.Identity.PlayerID != "account-7" || quote.Identity.RulesHash != state.Rules.ContentHash || quote.Identity.AIHash != state.AIControl.CatalogHash || quote.Revision != state.Revision || quote.Turn != state.Phase.Turn || quote.CityID != "own-city" || quote.Options == nil || quote.Options.Operation != "replace" || quote.Options.Status != "complete" || len(quote.Options.Items) != 1 || quote.Options.Items[0].Cost != 7 {
		t.Fatal("replacement exact source query lost scope/operation/canonical item")
	}
	raw, _ := json.Marshal(quote)
	if strings.Contains(string(raw), "FOREIGN_") {
		t.Fatal("owner replacement quote leaked unrelated queue/work/city")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	original, _ := json.Marshal(quote)
	state.Cities[1].Queue = []engine.ProductionItem{{ID: "UNRELATED_FOREIGN_CHANGE", Kind: engine.ProductionUnit, Cost: 999}}
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	other, err := NewAIGateway(svc).GovernorProductionReplacement(ctx, 44, "account-7", "own-city", state.Revision)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(other)
	if !bytes.Equal(original, encoded) {
		t.Fatal("unrelated hidden foreign queue changed own replacement result")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestAIReplacementQueryRejectsWrongActorRevisionPinsTerminalAndQueuedPhase(t *testing.T) {
	for _, kind := range []string{"foreign-city", "human", "old-revision", "legacy", "terminal", "queued", "wrong-game"} {
		t.Run(kind, func(t *testing.T) {
			state := replacementQueryState(t)
			city := "own-city"
			revision := state.Revision
			switch kind {
			case "foreign-city":
				city = "FOREIGN_CITY"
			case "human":
				state.Players[0].Controller = engine.ControllerHuman
				state.AIControl.Players = state.AIControl.Players[1:]
			case "old-revision":
				revision--
			case "legacy":
				state.AIControl = nil
			case "wrong-game":
				state.AIControl.GameID++
			case "terminal":
				state.Terminal = engine.TerminalState{Ended: true, Reason: "owner_ended", WinningPlayerID: "account-7"}
				state.Phase.ResolutionLocked = true
				state.AIControl.Players = nil
			case "queued":
				state.Phase.Mode = "simultaneous"
				state.Policy.Stage = "planning"
				state.Policy.Queue = []engine.TurnPolicyCommand{{Kind: "action", ActorID: "account-7", CommandID: "already-queued", IdempotencyKey: "already-queued", Payload: []byte(`{"schema_version":1,"id":"already-queued","actor_player_id":"account-7","type":"noop","payload":{}}`)}}
			}
			svc, mock := newMockService(t)
			mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
			if _, err := NewAIGateway(svc).GovernorProductionReplacement(context.Background(), 44, "account-7", city, revision); err == nil {
				t.Fatal("unauthorized/stale/unversioned query produced replacement authority")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
