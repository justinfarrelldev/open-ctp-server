package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Frozen original full-scan/value-copy fixture provider. This is deliberately
// not a production implementation or a replacement for the real SQL gateway.
func persistentHistoryFixtureBefore(s persistentActualHistory, ctx context.Context, gameID int64, actor string, through int64, from DiplomaticHistoryCursor, limit int) (DiplomaticHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return DiplomaticHistoryPage{}, err
	}
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion2, GameID: gameID, PlayerID: actor, RulesHash: s.input.RulesHash, CatalogHash: s.input.CatalogHash, ThroughSequence: through, From: from, Next: DiplomaticHistoryCursor{Sequence: through, ActorOrdinal: -1}, Complete: true}
	for _, event := range s.events {
		if event.Sequence > through || event.Sequence < from.Sequence || event.Sequence == from.Sequence && from.ActorOrdinal == -1 || event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, f := range event.AIObservations.Diplomacy {
			if f.PlayerID != actor {
				continue
			}
			f.Ordinal = ordinal
			ordinal++
			if event.Sequence == from.Sequence && f.Ordinal <= from.ActorOrdinal {
				continue
			}
			if len(page.Diplomacy) == limit {
				last := page.Diplomacy[len(page.Diplomacy)-1]
				page.Next = DiplomaticHistoryCursor{Sequence: last.Sequence, ActorOrdinal: last.Observation.Ordinal}
				page.Complete = false
				return page, nil
			}
			page.Diplomacy = append(page.Diplomacy, DiplomaticHistoryEntry{Sequence: event.Sequence, Revision: event.Sequence, Observation: f})
		}
	}
	return page, nil
}

func persistentHistoryFixtureJournal(n int) []engine.Event {
	events := make([]engine.Event, n)
	for i := range events {
		events[i] = engine.Event{ID: fmt.Sprint(i), Sequence: int64(i + 1), Payload: json.RawMessage(`{"unrelated":"still-retained"}`), AIObservations: &engine.AIObservationBatch{Diplomacy: []engine.AIDiplomaticObservation{
			{PlayerID: "own", Kind: "responded", ProposalID: fmt.Sprint(i), Ordinal: 99},
			{PlayerID: "other", Kind: "responded", ProposalID: "other"},
			{PlayerID: "own", Kind: "proposed", ProposalID: fmt.Sprint(i), Ordinal: 88},
		}}}
	}
	return events
}

func captureHistoryFixtureCall(fn func() (DiplomaticHistoryPage, error)) (page DiplomaticHistoryPage, err error, panicValue any) {
	defer func() { panicValue = recover() }()
	page, err = fn()
	return
}

func TestPersistentHistoryFixtureOriginalFullScanEquivalence(t *testing.T) {
	base := persistentHistoryFixtureJournal(8)
	for _, ordering := range []string{"ordered", "reversed", "duplicates-gaps", "nil-observations"} {
		events := append([]engine.Event(nil), base...)
		switch ordering {
		case "reversed":
			for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
				events[i], events[j] = events[j], events[i]
			}
		case "duplicates-gaps":
			for i := range events {
				events[i].Sequence = int64((i / 2) * 3)
			}
		case "nil-observations":
			for i := range events {
				if i%2 == 0 {
					events[i].AIObservations = nil
				}
			}
		}
		before, _ := json.Marshal(events)
		s := persistentActualHistory{input: ControllerInput{RulesHash: "rules", CatalogHash: "catalog"}, events: events}
		for _, actor := range []string{"own", "other", "absent"} {
			for through := int64(0); through <= 10; through++ {
				for seq := int64(0); seq <= 10; seq++ {
					for ordinal := -1; ordinal <= 2; ordinal++ {
						for _, limit := range []int{-1, 0, 1, 2, 7, 64} {
							from := DiplomaticHistoryCursor{Sequence: seq, ActorOrdinal: ordinal}
							got, err, panicked := captureHistoryFixtureCall(func() (DiplomaticHistoryPage, error) {
								return s.DiplomaticObservationHistoryV2(context.Background(), 7, actor, through, from, limit)
							})
							want, oldErr, oldPanic := captureHistoryFixtureCall(func() (DiplomaticHistoryPage, error) {
								return persistentHistoryFixtureBefore(s, context.Background(), 7, actor, through, from, limit)
							})
							if (err != nil) != (oldErr != nil) || !reflect.DeepEqual(got, want) || fmt.Sprint(panicked) != fmt.Sprint(oldPanic) {
								t.Fatal(ordering, actor, through, from, limit, got, want, err, oldErr, panicked, oldPanic)
							}
						}
					}
				}
			}
		}
		after, _ := json.Marshal(events)
		if string(before) != string(after) {
			t.Fatal("reader changed retained journal")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := persistentActualHistory{events: base}
	if _, err := s.DiplomaticObservationHistoryV2(ctx, 7, "own", 8, DiplomaticHistoryCursor{}, 64); err != context.Canceled {
		t.Fatal("lost cancellation", err)
	}
}

var persistentHistoryFixtureSink DiplomaticHistoryPage

func BenchmarkPersistentHistoryFixtureFullJournalScan(b *testing.B) {
	s := persistentActualHistory{events: persistentHistoryFixtureJournal(4101)}
	from := DiplomaticHistoryCursor{Sequence: 4100, ActorOrdinal: -1}
	for _, before := range []bool{true, false} {
		name := "indexed-row"
		if before {
			name = "original-whole-event-copy"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var err error
				if before {
					persistentHistoryFixtureSink, err = persistentHistoryFixtureBefore(s, context.Background(), 7, "own", 4101, from, 64)
				} else {
					persistentHistoryFixtureSink, err = s.DiplomaticObservationHistoryV2(context.Background(), 7, "own", 4101, from, 64)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
