package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSettlementHistoryCheckpointUsesOrdinaryWorkCASAndKeepsOtherFields(t *testing.T) {
	input, memory := settlementEventBaseline(t)
	raw := json.RawMessage(`{"large":9007199254740993,"nested":{"counter":1e+09},"phase":"scheduler","schema":"ctp2-2003-ai-controller-v1"}`)
	old, err := engine.NewAIPlayerWork("own", 1, 8, raw)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &old
	transition, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, memory)
	if err != nil {
		t.Fatal(err)
	}
	if transition.ExpectedSequence != 8 || transition.ExpectedHash != old.ContentHash || transition.Next.Sequence != 9 || transition.Next.PlayerID != "own" || !bytes.Contains(transition.Next.Data, []byte(`9007199254740993`)) || !bytes.Contains(transition.Next.Data, []byte(`1e+09`)) || !bytes.Contains(transition.Next.Data, []byte(`"phase":"scheduler"`)) {
		t.Fatalf("checkpoint lost CAS/other exact work: %+v", transition)
	}
	input.Work = &transition.Next
	restored, err := SettlementHistoryFromWork(context.Background(), input)
	if err != nil || restored == nil || !reflect.DeepEqual(memory, *restored) {
		t.Fatal("owned base64 component checkpoint restart changed memory")
	}
	if !bytes.Equal(old.Data, raw) {
		t.Fatal("preparing checkpoint mutated previous work")
	}
}
func TestSettlementCheckpointCannotRewindRevisionOrContractHistoricalBounds(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	first, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, baseline)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &first.Next
	oldRevision := baseline
	oldRevision.State.LastRevision = 0
	if _, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, oldRevision); err == nil {
		t.Error("checkpoint revision rewound behind saved component")
	}
	input.EventSequence = 2
	input.Projection.Revision = 2
	page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 0, 5, 6), settlementPopulationEvent(2, 1, 6, 5))
	peak, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, peak)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &saved.Next
	contracted := peak
	contracted.State.Bounds = baseline.State.Bounds
	if _, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, contracted); err == nil {
		t.Fatal("checkpoint erased historical intermediate-growth extent")
	}
}

func TestSettlementHistoryCheckpointRejectsForeignRollbackWrapAndCorruption(t *testing.T) {
	input, memory := settlementEventBaseline(t)
	transition, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, memory)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &transition.Next
	foreign := *input.Work
	foreign.PlayerID = "foreign"
	bad := input
	bad.Work = &foreign
	if _, err := SettlementHistoryFromWork(context.Background(), bad); err == nil {
		t.Fatal("foreign work read")
	}
	wrapped := *input.Work
	wrapped.Sequence = math.MaxUint64
	bad = input
	bad.Work = &wrapped
	if _, err := PrepareSettlementHistoryCheckpoint(context.Background(), bad, memory); err == nil {
		t.Fatal("work sequence wrap accepted")
	}
	altered := *input.Work
	altered.Data = append([]byte(nil), altered.Data...)
	altered.Data[len(altered.Data)-2] = 'x'
	bad = input
	bad.Work = &altered
	if _, err := SettlementHistoryFromWork(context.Background(), bad); err == nil {
		t.Fatal("corrupt component/work bytes accepted")
	}
	rollback := memory
	rollback.Cursor = CityHistoryCursor{ActorOrdinal: -1}
	rollback.TargetSequence = 0
	if _, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, rollback); err == nil {
		t.Fatal("stored history cursor rewound")
	}
}
