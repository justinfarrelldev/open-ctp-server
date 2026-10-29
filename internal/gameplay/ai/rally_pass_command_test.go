package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestRallyPassActualOrdinaryMoveGroupCheckpointRestartAndNoObsoleteReciprocal(t *testing.T) {
	ctx := context.Background()
	state := ownedCarrierTaskState(t)
	state.Tiles = append(state.Tiles, engine.Tile{ID: "middle", X: 1, Terrain: engine.TerrainPlains, Open: true}, engine.Tile{ID: "rendezvous", X: 2, Terrain: engine.TerrainPlains, Open: true})
	for i := range state.Units {
		if state.Units[i].ArmyID == "flight" {
			state.Units[i].TileID = "rendezvous"
		}
	}
	initial := make(map[string][2]int)
	for _, u := range state.Units {
		initial[u.ID] = [2]int{u.Movement, u.Fuel}
	}
	sourceIDs := []string{"army:deck", "army:flight"}
	identity := retail.ScheduleIdentity{GameID: 44, PlayerID: "own", Turn: 12, RulesVersion: state.Rules.Version, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash, Pass: 1}
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Projection: p, EventSequence: state.EventSequence}
		for i := range state.AIControl.Players {
			if state.AIControl.Players[i].PlayerID == "own" {
				in.Work = &state.AIControl.Players[i]
			}
		}
		return in
	}
	frame := func(in ControllerInput) (retail.RallyPassFrame, retail.AnalysisGridConfig) {
		own, err := ObserveOwnedArmies(ctx, in.Projection)
		if err != nil {
			t.Fatal(err)
		}
		live := make(map[string]bool)
		for _, agent := range own.Agents {
			live[agent.Agent.ID] = true
		}
		var selected []string
		for _, id := range sourceIDs {
			if live[id] {
				selected = append(selected, id)
			}
		}
		planner, err := NewOwnedRallyPlanner(ctx, in.Projection)
		if err != nil {
			t.Fatal(err)
		}
		eligible, err := planner.Assess(ctx, selected, "rendezvous", retail.GoalStrengthObservation{Known: true})
		if err != nil {
			t.Fatal(err)
		}
		byID := make(map[string]retail.RallyAgent)
		for _, agent := range eligible.Observation.Agents {
			byID[agent.ID] = agent
		}
		f := retail.RallyPassFrame{Identity: identity, Revision: in.Projection.Revision, Permission: eligible.Allowed, TooExpensive: eligible.TooExpensive}
		for _, id := range sourceIDs {
			agent, present := byID[id]
			if !present {
				agent = retail.RallyAgent{ID: id, Dead: true}
			}
			f.Agents = append(f.Agents, agent)
		}
		return f, eligible.Observation.Grid
	}
	f, grid := frame(input())
	pass, err := retail.NewRallyPass(ctx, identity, "actual-rally-pass", grid, f)
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err := pass.Next(ctx, f)
	if err != nil || step.Action == nil || step.Action.Kind != retail.RallyMovePrimary {
		t.Fatalf("actual source first action %+v/%v", step, err)
	}
	// Explicit TEST-ONLY protocol envelope proves accepted command/work CAS and
	// restart coupling. It is not a claimed complete production rally coordinator
	// component/slot-alias/reservation/transport driver.
	const fixtureKey = "rally_pass_fixture"
	prepare := func(in ControllerInput, p *retail.RallyPass) *engine.AIWorkTransition {
		raw, hash, err := retail.EncodeRallyPass(p)
		if err != nil {
			t.Fatal(err)
		}
		root, err := controllerWorkRoot(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		work, err := prepareControllerComponentWork(in, root, fixtureKey, raw, hash)
		if err != nil {
			t.Fatal(err)
		}
		return work
	}
	restore := func(in ControllerInput) *retail.RallyPass {
		root, err := controllerWorkRoot(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		var envelope controllerComponentEnvelope
		if err := json.Unmarshal(root[fixtureKey], &envelope); err != nil {
			t.Fatal(err)
		}
		p, err := retail.DecodeRallyPass(ctx, envelope.Data, envelope.SHA256, identity, "actual-rally-pass", grid)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("rally-pass"), RNG: noSettlementCheckpointRNG{}}
	submit := func(in ControllerInput, p *retail.RallyPass, candidate Candidate, group *OwnedRallyGroup, index int) {
		batch, err := NewControllerWorkBatch(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if err := batch.Append(ctx, prepare(batch.Input(), p)); err != nil {
			t.Fatal(err)
		}
		if group != nil {
			work, err := PrepareOwnedRallyGroupCheckpoint(ctx, batch.Input(), group)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(ctx, work); err != nil {
				t.Fatal(err)
			}
		}
		work, err := batch.Checkpoint(ctx)
		if err != nil {
			t.Fatal(err)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("rally-source-%d", index), ActorPlayerID: "own", Type: candidate.Type, Payload: candidate.Payload, AI: work}
		bad := command
		if command.Type == engine.CommandMoveUnit {
			bad.Payload = []byte(`{"unit_id":"flex","path":["missing"]}`)
		} else {
			bad.Payload = []byte(`{}`)
		}
		if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
			t.Fatal("rejected body mechanics accepted protocol progress")
		}
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale body/protocol work CAS applied twice")
		}
		saved, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(saved)
		if err != nil {
			t.Fatal(err)
		}
	}
	movement, err := NewOwnedGoalMovementPlanner(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	decision, err := movement.Plan(ctx, step.Action.ActorID, "rendezvous", nil)
	if err != nil || !decision.Known || decision.Command == nil {
		t.Fatalf("actual ordinary rendezvous path %+v/%v", decision, err)
	}
	firstAction := *step.Action
	submit(input(), pass, *decision.Command, nil, 0)
	pass = restore(input())
	f, _ = frame(input())
	pass, err = pass.Resolve(ctx, f, retail.RallyActionOutcome{ActionID: firstAction.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(ctx, f)
	if err != nil || step.Action == nil || step.Action.Kind != retail.RallyGroup {
		t.Fatalf("AI-041 actual co-location was undone by old reciprocal %+v/%v", step, err)
	}
	groupAction := *step.Action
	begin, err := BeginOwnedRallyGroup(ctx, input(), groupAction.ID, groupAction.ActorID, groupAction.OtherID)
	if err != nil || begin.Group == nil {
		t.Fatal("actual source group unavailable", err)
	}
	group := begin.Group
	for index := 1; index <= 4; index++ {
		in := input()
		if index > 1 {
			pass = restore(in)
			group, err = OwnedRallyGroupFromWork(ctx, in)
			if err != nil || group == nil {
				t.Fatal("restart lost body reservation")
			}
			f, _ = frame(in)
			pass, step, err = pass.Next(ctx, f)
			if err != nil || step.Action == nil || step.Action.ID != groupAction.ID {
				t.Fatal("partial grouping falsely resolved/rebound source pass")
			}
		}
		body, err := NextOwnedRallyGroupCommand(ctx, in, *group)
		if err != nil || body.Command == nil || !body.Known {
			t.Fatalf("actual group body command%d %+v/%v", index, body, err)
		}
		submit(in, pass, *body.Command, group, index)
	}
	in := input()
	pass = restore(in)
	group, err = OwnedRallyGroupFromWork(ctx, in)
	if err != nil || group == nil {
		t.Fatal(err)
	}
	body, err := NextOwnedRallyGroupCommand(ctx, in, *group)
	if err != nil || body.Status != retail.TaskComplete || body.Command != nil {
		t.Fatal("actual membership did not complete group body")
	}
	f, _ = frame(in)
	pass, err = pass.Resolve(ctx, f, retail.RallyActionOutcome{ActionID: groupAction.ID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	pass, step, err = pass.Next(ctx, f)
	if err != nil || !step.Done || !step.ReadyForGoal || step.Action != nil {
		t.Fatalf("actual moved/merged source pass not goal-ready %+v/%v", step, err)
	}
	for _, unit := range state.Units {
		before := initial[unit.ID]
		if unit.ArmyID == "deck" {
			if unit.TileID != "rendezvous" {
				t.Fatal("canonical rally destination changed")
			}
			if unit.ID == "flex" || unit.ID == "small-deck" {
				if unit.Movement != before[0]-200 {
					t.Fatal("moving member ordinary budget not spent")
				}
			} else if unit.Movement != before[0] {
				t.Fatal("grouping granted/spent passenger movement")
			}
		}
		if unit.Fuel != before[1] {
			t.Fatal("rally grouping invented fuel changes")
		}
	}
	// Terminal protocol progress and actual child cleanup ride a REAL ordinary
	// pass, not a bookkeeping noop or a separate mutable resource transaction.
	in = input()
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, prepare(batch.Input(), pass)); err != nil {
		t.Fatal(err)
	}
	clear, err := PrepareOwnedRallyGroupCheckpoint(ctx, batch.Input(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, clear); err != nil {
		t.Fatal(err)
	}
	transition, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "rally-source-terminal-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: transition}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(saved)
	if err != nil {
		t.Fatal(err)
	}
	finished := restore(input()).Checkpoint()
	if !finished.Done || !finished.ReadyForGoal {
		t.Fatal("ordinary terminal pass/restart lost actual rally completion")
	}
	remaining, err := OwnedRallyGroupFromWork(ctx, input())
	if err != nil || remaining != nil {
		t.Fatal("ordinary terminal pass did not clear completed physical group body")
	}
}
