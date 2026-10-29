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

func TestGoalCheckpointPersistsOnlyWithAcceptedOrdinaryCommandAndCanonicalRestart(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	queued, err := QueueMapGoals(context.Background(), input, memory, policies, []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}, {GoalID: "explore", Kind: retail.MapGoalExplore, X: 5, Y: 0}})
	if err != nil {
		t.Fatal(err)
	}
	transition, err := PrepareGoalMemoryCheckpoint(context.Background(), input, queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: "ctp2-supported-v2", ContentHash: input.RulesHash}, Revision: input.Projection.Revision, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Tiles: []engine.Tile{{ID: "origin", X: 0, Y: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "edge", X: 11, Y: 11, Terrain: engine.TerrainPlains, Open: true}}}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("goal-checkpoint"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "goal-step", ActorPlayerID: "own", Type: engine.CommandNoop, AI: transition}
	rejected := command
	rejected.Type = "invalid-command"
	if _, _, _, err := engine.Apply(state, rejected, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
		t.Fatal("rejected mechanics advanced source goal IDs/queue")
	}
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.RNG, state.RNG) {
		t.Fatal("goal progress introduced source RNG/resource authority")
	}
	raw, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &restored.AIControl.Players[0]
	input.Projection.Revision = restored.Revision
	input.EventSequence = restored.EventSequence
	loaded, err := GoalMemoryFromWork(context.Background(), input, policies)
	if err != nil || loaded == nil || !reflect.DeepEqual(*loaded, queued) {
		t.Fatal("ordinary aggregate restart changed native source pending goal chronology")
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("same source goal checkpoint CAS applied twice")
	}
}
