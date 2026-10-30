package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticRuntimeReviewUnknownHistoryPartialRemainderAndForgery(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	input := diplomaticRuntimeInput(p)
	memory, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 1
	input.Projection.Revision = 1
	fact := engine.AIDiplomaticObservation{Ordinal: 0, PlayerID: "own", Turn: 1, Kind: "contact", FromPlayerID: "own", ToPlayerID: "other"}
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion, GameID: 44, PlayerID: "own", RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: 1, From: memory.state.Cursor, Next: DiplomaticHistoryCursor{Sequence: 1, ActorOrdinal: 0}, Diplomacy: []DiplomaticHistoryEntry{{Sequence: 1, Revision: 1, Observation: fact}}}
	partial, err := ReplayDiplomaticHistory(ctx, input, p, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	end := page
	end.From = partial.state.Cursor
	end.Next = DiplomaticHistoryCursor{Sequence: 1, ActorOrdinal: -1}
	end.Complete = true
	end.Diplomacy = nil
	if _, err := ReplayDiplomaticHistory(ctx, input, p, partial, end); err == nil {
		t.Fatal("known partial-parent remainder silently dropped")
	}
	forged := partial
	forged.state = partial.Snapshot()
	forged.state.Peers[0].WarDesire.Known = true
	if err := validateDiplomaticRuntime(ctx, input, p, forged); err == nil {
		t.Fatal("fabricated cached war desire accepted")
	}
	input.Projection.Diplomacy.DiplomaticHistoryVersion = ""
	if _, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion); err == nil {
		t.Fatal("missing baseline became empty history")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ReplayDiplomaticHistory(canceled, input, p, memory, page); err == nil {
		t.Fatal("canceled history accepted")
	}
}
