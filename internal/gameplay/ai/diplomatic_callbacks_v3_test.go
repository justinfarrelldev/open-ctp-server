package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Source: Diplomat::ExecuteResponse2597 -> AddRejection1821, and
// AddThreat1898 -> ExecuteThreat2002. No seed draws. Native constructor turn1;
// FIRST peace violation -20 /3 truncates toward zero to -6. Rejected war uses
// RECEIVER's current PreemptiveAttack -10 and -50*0.5 = -25 trust. Influences
// remain pending (cached500) until the actual source RecomputeRegard phase.
func TestNativeDiplomaticOwnFinalRejectionAndRejectedThreatCallbacks(t *testing.T) {
	for _, callback := range []string{"sender-rejection", "receiver-war-threat", "sender-war-threat"} {
		t.Run(callback, func(t *testing.T) {
			ctx := context.Background()
			s, p, in := nativeDiplomacyFixture(t)
			m, err := NewNativeDiplomacy(ctx, in, p)
			if err != nil {
				t.Fatal(err)
			}
			own := in.Identity().PlayerID
			other := ""
			ownIndex, otherIndex := 0, 0
			for _, player := range s.Players {
				if player.ID == own {
					ownIndex = *player.NativeIndex
				} else if player.NativeIndex != nil && *player.NativeIndex > 0 {
					other = player.ID
					otherIndex = *player.NativeIndex
				}
			}
			from, to, fromIndex, toIndex := own, other, ownIndex, otherIndex
			if callback == "receiver-war-threat" {
				from, to, fromIndex, toIndex = other, own, otherIndex, ownIndex
			}
			id, _ := engine.NativeDiplomaticProposalID(fromIndex, toIndex, 1)
			entries := []DiplomaticHistoryEntry{}
			apply := func(actor, kind, body string) {
				t.Helper()
				command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: kind + "-" + actor, ActorPlayerID: actor, Type: kind, Payload: json.RawMessage(body)}
				next, events, _, err := engine.Apply(s, command, s.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("callbacks"), RNG: noSettlementCheckpointRNG{}})
				if err != nil {
					t.Fatal(err)
				}
				s = next
				in = ownedRallyPassInput(t, s)
				for _, event := range events {
					if event.AIObservations == nil {
						continue
					}
					ordinal := 0
					for _, f := range event.AIObservations.Diplomacy {
						if f.PlayerID == own {
							f.Ordinal = ordinal
							ordinal++
							entries = append(entries, DiplomaticHistoryEntry{Sequence: event.Sequence, Revision: s.Revision, Observation: f})
						}
					}
				}
			}
			apply(own, engine.CommandEstablishContact, `{"target_player_id":"`+other+`"}`)
			apply(from, engine.CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"`+to+`","kind":"peace"}`)
			apply(to, engine.CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
			if callback == "sender-rejection" {
				apply(from, engine.CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
			} else {
				apply(from, engine.CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"declare-war"}}`)
				apply(to, engine.CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
			}
			page := DiplomaticHistoryPage{Schema: NativeDiplomaticHistoryPageVersion, GameID: in.GameID, PlayerID: own, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: m.Snapshot().Core.Cursor, Next: DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Diplomacy: entries}
			m, err = ReplayNativeDiplomacy(ctx, in, p, m, page)
			if err != nil {
				t.Fatal(err)
			}
			peer := m.Snapshot().Core.Peers[0]
			wantTrust, wantDelta := int64(500), int64(0)
			if callback == "sender-rejection" {
				wantDelta = -6
			}
			if callback == "receiver-war-threat" {
				wantTrust = 475
				wantDelta = -10
			}
			if !peer.RegardComplete || !peer.TrustComplete || peer.Trust != wantTrust || peer.Regard.Total != 500 {
				t.Fatal("own observable callback left unknown or corrupted cache/trust", peer)
			}
			// Recompute a COPY without decay: this is source arithmetic evidence, not
			// permission to publish a cache update before the real source phase.
			if err := recomputePersistentPeer(ctx, m.Snapshot().Core.Source, &peer, 1, false); err != nil {
				t.Fatal(err)
			}
			if peer.Regard.Total != 300+wantDelta {
				t.Fatalf("callback influence got %d want %d", peer.Regard.Total, 300+wantDelta)
			}
			checkpoint, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
			if err != nil {
				t.Fatal(err)
			}
			in.Work = &checkpoint.Next
			restored, err := NativeDiplomacyFromWork(ctx, in, p)
			if err != nil || restored == nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(restored.Snapshot(), m.Snapshot()) {
				t.Fatal("callback source delta changed across restart")
			}
		})
	}
}
