package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestSettlementHistoryNeverSeedsFromForeignOrSpaceObjects(t *testing.T) {
	input := settlementControllerFixture()
	input.Projection.Cities[0].OwnerID = "foreign"
	input.Projection.Units = []visibility.UnitProjection{{ID: "foreign", OwnerID: "foreign", TileID: "8,8"}, {ID: "space", OwnerID: "own", TileID: "4,4", InSpace: true}}
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Memory.Bounds.Initialized || len(plan.Memory.Cities) != 0 || len(plan.Selection.Targets) != 0 {
		t.Fatal("foreign/space center seeded own empire history")
	}
}
func TestSettlementMemoryCodecStrictnessAndIndependentOwnership(t *testing.T) {
	input := settlementControllerFixture()
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := EncodeSettlementMemory(plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	digest := func(body []byte) string { sum := sha256.Sum256(body); return hex.EncodeToString(sum[:]) }
	for _, body := range [][]byte{append([]byte(" "), raw...), append(raw, []byte(" {}")...), bytes.Replace(raw, []byte(`"version":`), []byte(`"unexpected":1,"version":`), 1)} {
		if _, err := DecodeSettlementMemory(context.Background(), body, digest(body), plan.Memory.Identity); err == nil {
			t.Fatal("noncanonical/unknown/trailing memory admitted")
		}
	}
	foreign := plan.Memory.Identity
	foreign.GameID++
	if _, err := DecodeSettlementMemory(context.Background(), raw, hash, foreign); err == nil {
		t.Fatal("component bytes replayed in another game")
	}
	first, err := DecodeSettlementMemory(context.Background(), raw, hash, plan.Memory.Identity)
	if err != nil {
		t.Fatal(err)
	}
	second, err := DecodeSettlementMemory(context.Background(), raw, hash, plan.Memory.Identity)
	if err != nil {
		t.Fatal(err)
	}
	first.Cities[0].Population = 99
	if second.Cities[0].Population != 5 || plan.Memory.Cities[0].Population != 5 {
		t.Fatal("decoded memory aliases snapshot/caller")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DecodeSettlementMemory(ctx, raw, hash, plan.Memory.Identity); !errors.Is(err, context.Canceled) {
		t.Fatalf("decode cancellation=%v", err)
	}
}
func TestSettlementMemoryRejectsSourcePopulationOverflow(t *testing.T) {
	plan, err := PlanObservedSettlement(context.Background(), settlementControllerFixture(), nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	plan.Memory.Cities[0].Population = math.MaxInt32 + 1
	if _, _, err := EncodeSettlementMemory(plan.Memory); err == nil {
		t.Fatal("source population overflow accepted by durable codec")
	}
}

func TestSettlementPlannerRejectsChangedSameRevisionFactsAndPreservesPolicyIndependence(t *testing.T) {
	input := settlementControllerFixture()
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{MinimumDistance: 4})
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Cities[0].Population = 6
	if _, err := PlanObservedSettlement(context.Background(), input, &plan.Memory, retail.SettlementPolicy{}); err == nil {
		t.Fatal("changed immutable-revision own city facts accepted")
	}
	input = settlementControllerFixture()
	alternative, err := PlanObservedSettlement(context.Background(), input, &plan.Memory, retail.SettlementPolicy{MinimumScore: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(alternative.Memory, plan.Memory) || len(alternative.Selection.Targets) != 0 {
		t.Fatal("strategy selection rewrote persistent source empire geometry")
	}
	raw, _, err := EncodeSettlementMemory(plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored["version"] != SettlementMemoryVersion {
		t.Fatal("memory lacks explicit source component version")
	}
}
