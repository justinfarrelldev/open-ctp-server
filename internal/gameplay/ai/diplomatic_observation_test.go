package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticObservationPartialParentRetainsActualRevisionNotSnapshotRevision(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	input := diplomaticRuntimeInput(p)
	m, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 3
	input.Projection.Revision = 3
	f := engine.AIDiplomaticObservation{Ordinal: 0, PlayerID: "own", Kind: "contact", Turn: 1, FromPlayerID: "own", ToPlayerID: "a"}
	first := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion, GameID: 44, PlayerID: "own", RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: 3, From: m.state.Cursor, Next: DiplomaticHistoryCursor{Sequence: 1, ActorOrdinal: 0}, Diplomacy: []DiplomaticHistoryEntry{{Sequence: 1, Revision: 1, Observation: f}}}
	m, err = ReplayDiplomaticHistory(ctx, input, p, m, first)
	if err != nil {
		t.Fatal(err)
	}
	f.Ordinal = 1
	f.ToPlayerID = "b"
	tail := first
	tail.From = m.state.Cursor
	tail.Next = DiplomaticHistoryCursor{Sequence: 3, ActorOrdinal: -1}
	tail.Complete = true
	tail.Diplomacy = []DiplomaticHistoryEntry{{Sequence: 1, Revision: 1, Observation: f}}
	if _, err := ReplayDiplomaticHistory(ctx, input, p, m, tail); err != nil {
		t.Fatal("same immutable parent resumed at actual revision1, not snapshot3", err)
	}
	newer := input
	newer.EventSequence = 4
	newer.Projection.Revision = 4
	if _, err := ReplayDiplomaticHistory(ctx, newer, p, m, tail); err != nil {
		t.Fatal("saved fixed frontier3 could not resume after real command4", err)
	}
	tail.Diplomacy[0].Revision = 2
	if _, err := ReplayDiplomaticHistory(ctx, input, p, m, tail); err == nil {
		t.Fatal("same parent revision rebound")
	}
}
