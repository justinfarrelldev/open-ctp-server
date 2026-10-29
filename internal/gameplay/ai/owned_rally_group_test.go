package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func ownedRallyGroupFixture() ControllerInput {
	p := ownedRouteFixture()
	p.Rules.ContentHash = strings.Repeat("a", 64)
	p.Units[0].ArmyID = "target"
	p.Units[1].ArmyID = "source"
	extra := p.Units[1]
	extra.ID = "c"
	p.Units = append(p.Units, extra)
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: p.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Projection: p}
}

// CTPAgent::Group_With queues SECOND army members in REVERSE native order into
// the first army. Ordinary leave/join, not a private membership rewrite, confirms
// completion. Partial issued commands cannot count as a successful grouping.
func TestOwnedRallyGroupConsumesReverseSourceOrderThroughOrdinaryCommands(t *testing.T) {
	input := ownedRallyGroupFixture()
	begin, err := BeginOwnedRallyGroup(context.Background(), input, "rally-group-1", "army:target", "army:source")
	if err != nil || !begin.Known || begin.Group == nil {
		t.Fatalf("native co-located grouping=%+v %v", begin, err)
	}
	group := *begin.Group
	if len(group.Transfers) != 2 || group.Transfers[0] != "c" || group.Transfers[1] != "b" {
		t.Fatal("Group_With source reverse chronology lost")
	}
	step, err := NextOwnedRallyGroupCommand(context.Background(), input, group)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandArmyLeave || step.Command.EntityID != "c" {
		t.Fatal("first source member did not leave ordinarily in reverse order")
	}
	input.Projection.Units[2].ArmyID = ""
	input.Projection.Revision++
	step, err = NextOwnedRallyGroupCommand(context.Background(), input, group)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandArmyJoin || step.Command.EntityID != "c" {
		t.Fatal("accepted source leave did not continue with ordinary target join")
	}
	input.Projection.Units[2].ArmyID = "target"
	input.Projection.Revision++
	step, err = NextOwnedRallyGroupCommand(context.Background(), input, group)
	if err != nil || step.Command == nil || step.Command.EntityID != "b" || step.Status == retail.TaskComplete {
		t.Fatal("partial grouping completed before actual second transfer")
	}
	input.Projection.Units[1].ArmyID = "target"
	input.Projection.Revision++
	step, err = NextOwnedRallyGroupCommand(context.Background(), input, group)
	if err != nil || !step.Known || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("actual complete membership not recognized")
	}
}
func TestOwnedRallyGroupCreatesVirtualSoloTargetOnlyThroughOrdinaryAuthority(t *testing.T) {
	input := ownedRallyGroupFixture()
	input.Projection.Units[0].ArmyID = ""
	begin, err := BeginOwnedRallyGroup(context.Background(), input, "rally-group-1", "unit:a", "army:source")
	if err != nil || begin.Group == nil || !begin.Group.CreateTarget {
		t.Fatal("standalone native one-unit army had no explicit ordinary grouping plan")
	}
	step, err := NextOwnedRallyGroupCommand(context.Background(), input, *begin.Group)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandArmyCreate {
		t.Fatal("virtual one-unit target was mutated without ordinary create-army")
	}
	var payload struct {
		ArmyID  string   `json:"army_id"`
		UnitIDs []string `json:"unit_ids"`
	}
	if err := json.Unmarshal(step.Command.Payload, &payload); err != nil || payload.ArmyID != begin.Group.TargetArmyID || len(payload.UnitIDs) != 1 || payload.UnitIDs[0] != "a" {
		t.Fatal("native target creation bound unrelated units/army")
	}
	input.Projection.Units[0].ArmyID = "unrelated"
	input.Projection.Revision++
	step, err = NextOwnedRallyGroupCommand(context.Background(), input, *begin.Group)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Command != nil {
		t.Fatal("target regrouped into another task but was commandeered")
	}
}
