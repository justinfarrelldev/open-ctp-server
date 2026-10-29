package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSettlementEventCodecRejectsForeignUnknownNoncanonicalAndCorrupt(t *testing.T) {
	_, memory := settlementEventBaseline(t)
	raw, hash, err := EncodeSettlementEventMemory(memory)
	if err != nil {
		t.Fatal(err)
	}
	foreign := memory.State.Identity
	foreign.GameID++
	if _, err := DecodeSettlementEventMemory(context.Background(), raw, hash, foreign); err == nil {
		t.Fatal("cross-game event memory admitted")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", " "); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(pretty.Bytes())
	if _, err := DecodeSettlementEventMemory(context.Background(), pretty.Bytes(), hex.EncodeToString(sum[:]), memory.State.Identity); err == nil {
		t.Fatal("noncanonical history memory admitted")
	}
	unknown := append([]byte(`{"unknown":1,`), raw[1:]...)
	sum = sha256.Sum256(unknown)
	if _, err := DecodeSettlementEventMemory(context.Background(), unknown, hex.EncodeToString(sum[:]), memory.State.Identity); err == nil {
		t.Fatal("unknown event memory field admitted")
	}
	memory.Draining = true
	if _, _, err := EncodeSettlementEventMemory(memory); err == nil {
		t.Fatal("complete cursor with pending drain admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DecodeSettlementEventMemory(ctx, raw, hash, foreign); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-canceled history decode ignored")
	}
}
func TestSettlementWorkEnvelopeDigestAndUnknownFieldsCannotBeSubstituted(t *testing.T) {
	input, memory := settlementEventBaseline(t)
	transition, err := PrepareSettlementHistoryCheckpoint(context.Background(), input, memory)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(transition.Next.Data, &root); err != nil {
		t.Fatal(err)
	}
	var envelope settlementHistoryEnvelope
	if err := json.Unmarshal(root[settlementHistoryWorkKey], &envelope); err != nil {
		t.Fatal(err)
	}
	envelope.SHA256 = strings.Repeat("0", 64)
	root[settlementHistoryWorkKey], _ = json.Marshal(envelope)
	data, _ := json.Marshal(root)
	forged, err := engine.NewAIPlayerWork(input.Projection.ViewerPlayerID, input.Projection.Turn, 1, data)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &forged
	if _, err := SettlementHistoryFromWork(context.Background(), input); err == nil {
		t.Fatal("valid outer work digest hid corrupt component digest")
	}
}
func TestSettlementHistoryNegativeLegacyOriginUsesPinnedPublicCoordinates(t *testing.T) {
	input := settlementControllerFixture()
	input.EventSequence = 1
	input.Projection.World.MinX = -10
	for index := range input.Projection.Tiles {
		input.Projection.Tiles[index].X -= 10
	}
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := BeginSettlementCityHistory(context.Background(), input, plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 2
	input.Projection.Revision = 2
	page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 0, 5, 6), settlementPopulationEvent(2, 1, 6, 5))
	for index := range page.Cities {
		page.Cities[index].Observation.X = -6
	}
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page)
	if err != nil || memory.State.Bounds.XStart != 2 || memory.State.Bounds.XLength != 4 {
		t.Fatalf("negative origin replay=%+v %v", memory, err)
	}
}
