package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeLifecycleReplayInput(t *testing.T) ControllerInput {
	t.Helper()
	state, _ := schedulerRuntimeFixture(t, `BASE {MinSettleScore 1 MinSettleDistance 3 DistanceModifierFactor -50 Special {AttackMatch 1 DefenseMatch 1 RangedMatch 1 BombardMatch 1 ValueMatch 1} GoalElement {Goal LAND Priority 500 MaxEval 2 MaxExec 2}}`)
	in := ownedRallyPassInput(t, state)
	hash := strings.Repeat("a", 64)
	in.Projection.NativeLifecycle = &engine.NativeLifecycleCursor{Baseline: engine.NativeObserverLifecycleBaseline{PlayerID: in.Projection.ViewerPlayerID, NativeIdentityHash: hash, BirthTurn: 1, UnitIDs: []string{"z", "a"}, Armies: []engine.Army{}}, LastMutation: 2}
	return in
}
func nativeLifecycleReplayPage(in ControllerInput) NativeLifecycleHistoryPage {
	actor := in.Projection.ViewerPlayerID
	hash := in.Projection.NativeLifecycle.Baseline.NativeIdentityHash
	before := engine.AIPhysicalUnitFact{UnitID: "z", TypeID: "TYPE", TileID: "home", Health: 1, Movement: 1}
	first := engine.NativeLifecycleObservation{Ordinal: 0, Turn: 1, PlayerID: actor, NativeIdentityHash: hash, Mutation: 1, Kind: "unit-removed", OwnBefore: []engine.AIPhysicalUnitFact{before}, OwnAfter: []engine.AIPhysicalUnitFact{}, ArmiesBefore: []engine.AIPhysicalArmyFact{}, ArmiesAfter: []engine.AIPhysicalArmyFact{}}
	second := first
	second.Ordinal = 1
	second.Mutation = 2
	second.Kind = "unit-created"
	second.OwnBefore = []engine.AIPhysicalUnitFact{}
	second.OwnAfter = []engine.AIPhysicalUnitFact{before}
	return NativeLifecycleHistoryPage{Schema: NativeLifecycleHistoryPageVersion, GameID: in.GameID, PlayerID: actor, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, ThroughSequence: in.EventSequence, From: NativeLifecycleHistoryCursor{ActorOrdinal: -1}, Next: NativeLifecycleHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, Complete: true, Mutations: []NativeLifecycleHistoryEntry{{Sequence: 1, Revision: 1, Observation: first}, {Sequence: 1, Revision: 1, Observation: second}}}
}
func TestNativeLifecycleReplaySameIDRecreationRetainsPositiveSourceBirthAndOrder(t *testing.T) {
	ctx := context.Background()
	in := nativeLifecycleReplayInput(t)
	in.EventSequence = 3
	in.Projection.Revision = 3
	memory, err := InitializeObservedNativeLifecycle(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	page := nativeLifecycleReplayPage(in)
	next, err := ReplayObservedNativeLifecycle(ctx, in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	if next.LastMutation != 2 || len(next.Members) != 2 || next.Members[0].UnitID != "a" || next.Members[1].UnitID != "z" || next.Members[1].ArrivalMutation != 2 {
		t.Fatal("recreated current ID rebound old source birth or ID sorting", next)
	}
	if memory.LastMutation != 0 || memory.Members[0].UnitID != "z" {
		t.Fatal("replay mutated original")
	}
	raw, err := EncodeObservedNativeLifecycle(ctx, in, next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeObservedNativeLifecycle(ctx, in, raw)
	if err != nil || !reflect.DeepEqual(restored, next) {
		t.Fatal("restart changed source refs", restored, err)
	}
	if _, err := ReplayObservedNativeLifecycle(ctx, in, next, page); err == nil {
		t.Fatal("old page replayed as new history")
	}
}
func TestNativeLifecycleReplayNeverAcceptsMissingReorderedOrSubstitutedCallback(t *testing.T) {
	for _, kind := range []string{"gap", "birth", "actor", "frontier", "ordinal", "before", "duplicate", "unproven-complete"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			in := nativeLifecycleReplayInput(t)
			in.EventSequence = 3
			in.Projection.Revision = 3
			memory, err := InitializeObservedNativeLifecycle(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			page := nativeLifecycleReplayPage(in)
			switch kind {
			case "gap":
				page.Mutations[0].Observation.Mutation = 2
			case "birth":
				page.Mutations[0].Observation.NativeIdentityHash = strings.Repeat("b", 64)
			case "actor":
				page.PlayerID = "foreign"
			case "frontier":
				page.ThroughSequence--
			case "ordinal":
				page.Mutations[1].Observation.Ordinal = 0
			case "before":
				page.Mutations[0].Observation.OwnBefore[0].ArmyID = "unknown-old-group"
			case "duplicate":
				page.Mutations[1].Observation.Kind = "unit-acquired"
				page.Mutations[1].Observation.OwnAfter[0].UnitID = "a"
			case "unproven-complete":
				page.Mutations = nil
			}
			if _, err := ReplayObservedNativeLifecycle(ctx, in, memory, page); err == nil {
				t.Fatal("unproven native lifecycle history admitted", kind)
			}
		})
	}
}
func TestNativeLifecycleReplayChecksSourceGroupPrefixAndKeepsMemberOrder(t *testing.T) {
	ctx := context.Background()
	in := nativeLifecycleReplayInput(t)
	in.EventSequence = 3
	in.Projection.Revision = 3
	memory, _ := InitializeObservedNativeLifecycle(ctx, in)
	page := nativeLifecycleReplayPage(in)
	for i, id := range []string{"z", "a"} {
		f := &page.Mutations[i].Observation
		f.Kind = "unit-grouped"
		f.OwnBefore = []engine.AIPhysicalUnitFact{{UnitID: id, TileID: "home", Health: 1, Movement: 1}}
		after := f.OwnBefore[0]
		after.ArmyID = "group"
		f.OwnAfter = []engine.AIPhysicalUnitFact{after}
		f.ArmiesAfter = []engine.AIPhysicalArmyFact{{ArmyID: "group", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: append([]string(nil), []string{"z", "a"}[:i+1]...)}}
	}
	next, err := ReplayObservedNativeLifecycle(ctx, in, memory, page)
	if err != nil || len(next.Armies) != 1 || !reflect.DeepEqual(next.Armies[0].UnitIDs, []string{"z", "a"}) {
		t.Fatal("actual group prefixes lost", next, err)
	}
	raw, _ := json.Marshal(page)
	var bad NativeLifecycleHistoryPage
	_ = json.Unmarshal(raw, &bad)
	bad.Mutations[0].Observation.ArmiesAfter[0].UnitIDs = []string{"z", "a"}
	if _, err := ReplayObservedNativeLifecycle(ctx, in, memory, bad); err == nil {
		t.Fatal("future final snapshot replaced actual first group prefix")
	}
}

type nativeReplayHistorySource struct {
	pages []NativeLifecycleHistoryPage
	calls int
}

func (s *nativeReplayHistorySource) NativeLifecycleObservationHistory(_ context.Context, _ int64, _ string, through int64, from NativeLifecycleHistoryCursor, _ int) (NativeLifecycleHistoryPage, error) {
	if s.calls >= len(s.pages) {
		return NativeLifecycleHistoryPage{}, fmt.Errorf("unexpected source page")
	}
	p := s.pages[s.calls]
	s.calls++
	if p.ThroughSequence != through || p.From != from {
		return NativeLifecycleHistoryPage{}, fmt.Errorf("source fixed frontier changed")
	}
	return p, nil
}
func TestNativeLifecycleDrainUsesActualDistinctPagesAndNeedsCurrentPhysicalProof(t *testing.T) {
	ctx := context.Background()
	in := nativeLifecycleReplayInput(t)
	in.EventSequence = 3
	in.Projection.Revision = 3
	memory, _ := InitializeObservedNativeLifecycle(ctx, in)
	whole := nativeLifecycleReplayPage(in)
	first := whole
	first.Mutations = whole.Mutations[:1]
	first.Next = NativeLifecycleHistoryCursor{Sequence: 1, ActorOrdinal: 0}
	first.Complete = false
	second := whole
	second.From = first.Next
	second.Mutations = whole.Mutations[1:]
	source := &nativeReplayHistorySource{pages: []NativeLifecycleHistoryPage{first, second}}
	next, known, err := DrainObservedNativeLifecycle(ctx, in, memory, source)
	if err != nil || known || next.LastMutation != 2 || next.Draining || source.calls != 2 {
		t.Fatal("source drain/completion confused with missing current physical proof", next, known, source.calls, err)
	}
	if _, known, err := DrainObservedNativeLifecycle(ctx, in, next, nil); err != nil || known {
		t.Fatal("missing current physical proof became known after source drain", known, err)
	}
}

func TestNativeLifecycleReplaySameImmutableParentCannotChangeRevisionOnContinuation(t *testing.T) {
	ctx := context.Background()
	in := nativeLifecycleReplayInput(t)
	in.EventSequence = 3
	in.Projection.Revision = 3
	memory, _ := InitializeObservedNativeLifecycle(ctx, in)
	whole := nativeLifecycleReplayPage(in)
	first := whole
	first.Mutations = whole.Mutations[:1]
	first.Next = NativeLifecycleHistoryCursor{Sequence: 1, ActorOrdinal: 0}
	first.Complete = false
	memory, err := ReplayObservedNativeLifecycle(ctx, in, memory, first)
	if err != nil {
		t.Fatal(err)
	}
	continued := whole
	continued.From = first.Next
	continued.Mutations = append([]NativeLifecycleHistoryEntry(nil), whole.Mutations[1:]...)
	continued.Mutations[0].Revision = 2
	if _, err := ReplayObservedNativeLifecycle(ctx, in, memory, continued); err == nil {
		t.Fatal("one immutable parent event changed revision between source pages")
	}
}

func TestNativeLifecycleReplayTypedTraderNeverBecomesArmyResource(t *testing.T) {
	ctx := context.Background()
	in := nativeLifecycleReplayInput(t)
	in.EventSequence = 3
	in.Projection.Revision = 3
	memory, err := InitializeObservedNativeLifecycle(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	page := nativeLifecycleReplayPage(in)
	professional := false
	trader := engine.NativeTraderFact{UnitID: "actual-trader", TypeID: "UNIT_CARAVAN", TransportPoints: 1, Health: &engine.NativeUnitHealth{Version: engine.NativeUnitHealthVersion, Current: 10, Professional: &professional}, Movement: &engine.NativeUnitMovement{Version: engine.NativeUnitMovementVersion, Current: 1}}
	for n := range page.Mutations {
		f := &page.Mutations[n].Observation
		f.OwnBefore = []engine.AIPhysicalUnitFact{}
		f.OwnAfter = []engine.AIPhysicalUnitFact{}
		f.Trader = &engine.NativeTraderObservation{Version: rules.NativeTradeRoutesVersion}
		if n == 0 {
			f.Kind = "trader-created"
			f.Trader.After = &trader
		} else {
			f.Kind = "trader-removed"
			f.Trader.Before = &trader
		}
	}
	next, err := ReplayObservedNativeLifecycle(ctx, in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	if next.LastMutation != 2 || !reflect.DeepEqual(next.Members, memory.Members) || !reflect.DeepEqual(next.Armies, memory.Armies) {
		t.Fatal("typed pool trader became/deleted ordinary army membership", next, memory)
	}
}
