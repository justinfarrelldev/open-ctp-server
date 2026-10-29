package ai

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"strings"
	"testing"
	"time"
)

func TestActualNativeEmbassyPreviewOrdinaryRelationAndReadinessAfterRestart(t *testing.T) {
	state, _ := actualNativePartyState(t)
	rt, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	distance := 1
	rt.Orders = append(rt.Orders, rules.RuntimeOrderDefinition{ID: "ORDER_ESTABLISH_EMBASSY", SourceIndex: 1, EventName: "EstablishEmbassyOrder", Gold: 0, Move: 100, Range: &distance, TargetPretest: []string{"EnemyCity"}, UnitPretest: []string{"EstablishEmbassy"}})
	rt.OrderBindings = append(rt.OrderBindings, rules.RuntimeOrderBinding{Command: engine.CommandEstablishEmbassy, OrderID: "ORDER_ESTABLISH_EMBASSY"})
	for i := range rt.Units {
		rt.Units[i].OrderAbilities.Pretests = append(rt.Units[i].OrderAbilities.Pretests, "EstablishEmbassy")
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	state.Units[0].Effects = append(state.Units[0].Effects, engine.Effect{Kind: engine.EffectSpecialEmbassy})
	input := func() ControllerInput {
		projection, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		return ControllerInput{GameID: 41, Version: engine.AIControllerVersion, RulesHash: hash, CatalogHash: strings.Repeat("b", 64), Projection: projection}
	}
	before := input()
	if len(before.Projection.EmbassyPlayerIDs) != 0 {
		t.Fatal("embassy intelligence rights exist before action")
	}
	tester, err := NewOwnedOrderTester(context.Background(), before)
	if err != nil {
		t.Fatal(err)
	}
	target, err := tester.ObserveTarget(context.Background(), "unit:diplomat", "ORDER_ESTABLISH_EMBASSY", retail.OrderArmy, "target")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := tester.Test(context.Background(), target)
	if err != nil || !preview.Decision.Known || preview.Decision.Value != retail.GoalOrderOK || !preview.AllTopLevelReady.Value {
		t.Fatalf("actual native embassy preview %+v/%v", preview, err)
	}
	payload, _ := json.Marshal(engine.SpecialActionPayload{UnitID: "diplomat", CityID: "foreign"})
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-native-embassy", ActorPlayerID: "own", Type: engine.CommandEstablishEmbassy, Payload: payload}
	next, _, _, err := engine.Apply(state, command, state.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-embassy"), RNG: noSettlementCheckpointRNG{}})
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
	after := input()
	if len(after.Projection.EmbassyPlayerIDs) != 1 || after.Projection.EmbassyPlayerIDs[0] != "enemy" {
		t.Fatal("ordinary embassy did not establish actual owner intelligence rights")
	}
	if after.Projection.Diplomacy.Gold != 1000 || state.Units[0].Movement != 200 || !*state.Units[0].ActionState.UsedSpecial {
		t.Fatal("native embassy repeated source free-action debit or borrowed party price")
	}
	tester, err = NewOwnedOrderTester(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tester.Test(context.Background(), target); err == nil {
		t.Fatal("pre-embassy context reused after ordinary event/restart")
	}
	target, err = tester.ObserveTarget(context.Background(), "unit:diplomat", "ORDER_ESTABLISH_EMBASSY", retail.OrderArmy, "target")
	if err != nil {
		t.Fatal(err)
	}
	preview, err = tester.Test(context.Background(), target)
	if err != nil || !preview.Decision.Known || preview.Decision.Value != retail.GoalOrderNoMovement || preview.AllTopLevelReady.Value {
		t.Fatal("native post-embassy actual readiness not consumed")
	}
}
