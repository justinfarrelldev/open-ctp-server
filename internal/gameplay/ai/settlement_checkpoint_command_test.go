package ai

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type noSettlementCheckpointRNG struct{}

func (noSettlementCheckpointRNG) Next(string, uint64) (uint64, uint64) {
	panic("settlement checkpoint must not consume random numbers")
}
func TestSettlementReplayCheckpointCommitsOnlyWithAcceptedOrdinaryCommand(t *testing.T) {
	input, memory := settlementEventBaseline(t)
	transition, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, memory)
	if err != nil {
		t.Fatal(err)
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: "ctp2-supported-v2", ContentHash: input.RulesHash}, Revision: input.Projection.Revision, EventSequence: input.EventSequence, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{"own"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Cities: []engine.City{{ID: "home", OwnerID: "own", TileID: "4,4", Population: 5}}}
	for _, tile := range input.Projection.Tiles {
		state.Tiles = append(state.Tiles, engine.Tile{ID: tile.ID, X: tile.X, Y: tile.Y, Terrain: engine.TerrainPlains, Open: true})
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("settlement-checkpoint"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-step", ActorPlayerID: "own", Type: engine.CommandNoop, AI: transition}
	rejected := command
	rejected.Type = "invalid-command"
	if _, _, _, err := engine.Apply(state, rejected, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
		t.Fatal("rejected mechanics committed observation progress")
	}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.AIControl.Players) != 1 || !reflect.DeepEqual(state.RNG, next.RNG) || events[0].AIObservations != nil {
		t.Fatal("ordinary checkpoint created resources/randomness/observation facts")
	}
	saved, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.DecodeCanonicalStateJSON(saved)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &restored.AIControl.Players[0]
	input.EventSequence = restored.EventSequence
	input.Projection.Revision = restored.Revision
	loaded, err := SettlementHistoryFromWork(context.Background(), input)
	if err != nil || loaded == nil || !reflect.DeepEqual(*loaded, memory) {
		t.Fatal("canonical restart lost exact component bytes/cursor")
	}
	if _, err := PlanSettlementFromEventMemory(context.Background(), input, *loaded, retail.SettlementPolicy{}); err == nil {
		t.Fatal("accepted command's newer event frontier was silently considered consumed")
	}
	// A final page must continue into an ordinary decision/pass, not repeatedly
	// emit standalone bookkeeping noops chasing the event created by each noop.
	page := settlementPage(input, loaded.Cursor, CityHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}, true)
	drained, err := ReplaySettlementCityHistory(context.Background(), input, *loaded, page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanSettlementFromEventMemory(context.Background(), input, drained, retail.SettlementPolicy{}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale checkpoint CAS was applied twice")
	}
}
