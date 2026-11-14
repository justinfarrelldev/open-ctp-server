package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Diplomat::GetBaseRegard1180 and UpdateAttributes4597: separate source facts,
// not legacy Treaty strings. Pollution gives trust but NOT FRIEND base; alliance
// gives ALLIED base. Cached constructor500 survives until real recomputation.
func TestNativeDiplomaticPactsFeedSourceBaseAndPactTrustBeforeNoWarBonus(t *testing.T) {
	for _, kind := range []string{"alliance", "military-pact", "research-pact", "trade", "pollution-pact", "ceasefire"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			_, p, in := nativeDiplomacyFixture(t)
			m, err := NewNativeDiplomacy(ctx, in, p)
			if err != nil {
				t.Fatal(err)
			}
			s := m.Snapshot()
			own := s.Core.Identity.PlayerID
			peerID := ""
			for _, id := range s.Core.Participants {
				if id != own {
					peerID = id
					break
				}
			}
			peer, err := persistentPeer(&s.Core, peerID)
			if err != nil {
				t.Fatal(err)
			}
			peer.Contact = true
			a, b := own, peerID
			if b < a {
				a, b = b, a
			}
			f := engine.AIDiplomaticObservation{PlayerID: own, Turn: 1, FromPlayerID: own, ToPlayerID: peerID}
			if err := replaceNativePairPacts(&s, f, []engine.DiplomaticPact{{A: a, B: b, Kind: kind, FromPlayerID: own, ToPlayerID: peerID, Generation: 1, StartedTurn: 1}}); err != nil {
				t.Fatal(err)
			}
			peer = &s.Core.Peers[0]
			if peer.Regard.Total != 500 {
				t.Fatal("acceptance recomputed constructor cache")
			}
			if err := recomputePersistentPeer(ctx, s.Core.Source, peer, 1, false); err != nil {
				t.Fatal(err)
			}
			want := int64(300)
			if kind == "alliance" {
				want = 900
			}
			if kind == "military-pact" || kind == "research-pact" || kind == "trade" {
				want = 700
			}
			if peer.Regard.Total != want {
				t.Fatalf("source base got%d want%d", peer.Regard.Total, want)
			}
			// Explicit own callback source fixture: pact+7 THEN no-war+3 iff trust<520.
			s.Callbacks.Default.HasPactTrustBonus = 7
			peer.Trust = 519
			peer.History.PeaceActive = true
			q := DiplomaticIncursionQuote{Positives: []string{}, Unknown: []string{}}
			if err := advanceDiplomaticAttributesAndRegard(ctx, p, &s.Core, 1, q, s.Callbacks); err != nil {
				t.Fatal(err)
			}
			expected := int64(526)
			if kind == "trade" || kind == "ceasefire" {
				expected = 522
			}
			if s.Core.Peers[0].Trust != expected {
				t.Fatal("pact trust source order/eligibility", s.Core.Peers[0].Trust, expected)
			}
		})
	}
}

// UpdateAttributes skips military/alliance incursion scans independently of
// stale prior stamps. Missing apparent foreign cargo must not erase that skip.
func TestNativeDiplomaticAlliedPactSkipsCurrentIncursionWithoutGuessingForeignFacts(t *testing.T) {
	_, p, in := nativeDiplomacyFixture(t)
	m, err := NewNativeDiplomacy(context.Background(), in, p)
	if err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	own := s.Core.Identity.PlayerID
	other := ""
	for _, id := range s.Core.Participants {
		if id != own {
			other = id
			break
		}
	}
	peer, err := persistentPeer(&s.Core, other)
	if err != nil {
		t.Fatal(err)
	}
	peer.Contact = true
	stamp := int64(-1)
	peer.LastIncursion = &stamp
	peer.NativePacts = &NativeDiplomaticPactFacts{Military: true}
	q := DiplomaticIncursionQuote{Positives: []string{other}, Unknown: []string{}, UnknownOwner: true}
	if err := advanceDiplomaticAttributesAndRegard(context.Background(), p, &s.Core, 1, q, s.Callbacks); err != nil {
		t.Fatal(err)
	}
	if s.Core.Peers[0].LastIncursion == nil || *s.Core.Peers[0].LastIncursion != -1 {
		t.Fatal("allied source exclusion turned absent foreign intel into incursion")
	}
}

func TestNativeDiplomaticTypedPaymentCallbackNamesMatchActualSourceEnums(t *testing.T) {
	for raw, want := range map[string]string{"PROPOSAL_OFFER_GIVE_GOLD": "offer-give-gold", "PROPOSAL_REQUEST_GIVE_GOLD": "request-give-gold", "PROPOSAL_OFFER_GIVE_ADVANCE": "offer-give-advance", "PROPOSAL_REQUEST_GIVE_ADVANCE": "request-give-advance"} {
		if got := nativeDiplomaticProposalTerm(raw); got != want {
			t.Fatalf("source callback term %s got %q want %q", raw, got, want)
		}
	}
}
