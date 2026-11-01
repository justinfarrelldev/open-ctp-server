package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// AddAgreement binds OFFER to original sender and REQUEST to original receiver;
// actual directional stop receipts, not pending terms, drive own cache/history.
// Constructor turn1, advanceZ, no RNG: acceptance start1 and real cancellation
// end1 survive native work/canonical restart without rewriting the other slot.
func TestNativeDiplomacyActualDirectionalResearchStopReceiptsAndCancellation(t *testing.T) {
	for _, kind := range []string{"offer-stop-research", "request-stop-research"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			s, p, in := nativeDiplomacyFixture(t)
			m, err := NewNativeDiplomacy(ctx, in, p)
			if err != nil {
				t.Fatal(err)
			}
			birth, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
			if err != nil {
				t.Fatal(err)
			}
			fromIndex, toIndex := 0, 0
			for _, player := range s.Players {
				if player.ID == "own" {
					fromIndex = *player.NativeIndex
				} else if player.ID == "enemy" {
					toIndex = *player.NativeIndex
				}
			}
			id, err := engine.NativeDiplomaticProposalID(fromIndex, toIndex, 1)
			if err != nil {
				t.Fatal(err)
			}
			entries := []DiplomaticHistoryEntry{}
			apply := func(actor, command, body string, work *engine.AIWorkTransition) {
				t.Helper()
				next, events, _, err := engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: command, ActorPlayerID: actor, Type: command, Payload: json.RawMessage(body), AI: work}, s.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-stop"), RNG: noSettlementCheckpointRNG{}})
				if err != nil {
					t.Fatal(err)
				}
				s = next
				raw, err := engine.CanonicalStateJSON(s)
				if err != nil {
					t.Fatal(err)
				}
				s, err = engine.DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				if work != nil {
					loaded, err := NativeDiplomacyFromWork(ctx, ownedRallyPassInput(t, s), p)
					if err != nil || loaded == nil {
						t.Fatal(err)
					}
					m = *loaded
				}
				for _, event := range events {
					if event.AIObservations == nil {
						continue
					}
					ordinal := 0
					for _, f := range event.AIObservations.Diplomacy {
						if f.PlayerID == "own" {
							f.Ordinal = ordinal
							ordinal++
							entries = append(entries, DiplomaticHistoryEntry{Sequence: event.Sequence, Revision: s.Revision, Observation: f})
						}
					}
				}
			}
			replay := func() {
				t.Helper()
				in = ownedRallyPassInput(t, s)
				page := DiplomaticHistoryPage{Schema: NativeDiplomaticHistoryPageVersion, GameID: in.GameID, PlayerID: "own", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: m.Snapshot().Core.Cursor, Next: DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Diplomacy: entries}
				var err error
				m, err = ReplayNativeDiplomacy(ctx, in, p, m, page)
				if err != nil {
					t.Fatal(err)
				}
				entries = nil
			}
			apply("own", engine.CommandEstablishContact, `{"target_player_id":"enemy"}`, birth)
			apply("own", engine.CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"enemy","kind":"`+kind+`","advance_id":"Z"}`, nil)
			apply("enemy", engine.CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`, nil)
			replay()
			peer := m.Snapshot().Core.Peers[0]
			promise, opposite := peer.OwnStop, peer.OtherStop
			if kind == "request-stop-research" {
				promise, opposite = peer.OtherStop, peer.OwnStop
			}
			if promise == nil || promise.AdvanceID != "Z" || promise.Start != 1 || promise.End != nil || opposite != nil {
				t.Fatal("actual directional native stop receipt not consumed", peer)
			}
			checkpoint, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
			if err != nil {
				t.Fatal(err)
			}
			apply("own", engine.CommandCancelResearchStop, `{"target_player_id":"enemy"}`, checkpoint)
			replay()
			peer = m.Snapshot().Core.Peers[0]
			promise = peer.OwnStop
			if kind == "request-stop-research" {
				promise = peer.OtherStop
			}
			if promise == nil || promise.End == nil || *promise.End != 1 {
				t.Fatal("native stop cancellation lost actual first end", peer)
			}
			checkpoint, err = PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
			if err != nil {
				t.Fatal(err)
			}
			in.Work = &checkpoint.Next
			restored, err := NativeDiplomacyFromWork(ctx, in, p)
			if err != nil || restored == nil {
				t.Fatal(err)
			}
		})
	}
}
