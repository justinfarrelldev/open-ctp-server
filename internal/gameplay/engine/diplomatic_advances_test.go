package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func diplomaticAdvanceFixture(t *testing.T) State {
	t.Helper()
	s, p := diplomaticProtocolConfiguredFixture(t, func(r *rules.RuntimeRules) {
		minimum := 2
		r.Constants.AdvanceChoicesMin = &minimum
		r.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 2}
		for n := range r.Advances {
			r.Advances[n].SourceIndex = n + 1
		}
		n := len(r.Advances)
		r.Advances = append(r.Advances, rules.RuntimeAdvanceDefinition{ID: "Z", SourceIndex: n + 1, Cost: 5}, rules.RuntimeAdvanceDefinition{ID: "A", SourceIndex: n + 2, Cost: 5})
	})
	r, _ := runtimeRulesForState(s)
	for _, a := range r.Advances {
		if a.ID != "Z" && a.ID != "A" {
			s.Nations[1].Advances = append(s.Nations[1].Advances, a.ID)
		}
	}
	s.Nations[0].Advances = []string{"Z"}
	none := ""
	var err error
	s, err = InitializePlayerResearchOffers(context.Background(), s, "player-b", &none)
	if err != nil {
		t.Fatal(err)
	}
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	return applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
}

// Execute_Proposal -> GrantAdvance -> actual shared acquisition/cache callback.
// OFFER must genuinely be owned by its sender at send; REQUEST cannot disclose
// the receiver's private ownership merely by naming an arbitrary pinned advance.
func TestNativeDiplomaticAdvanceTransferUsesActualSharedResearchAcquisition(t *testing.T) {
	s := diplomaticAdvanceFixture(t)
	s.Nations[1].ResearchProgress = 3
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-give-advance","advance_id":"Z"}`)
	if containsString(s.Nations[1].Advances, "Z") {
		t.Fatal("pending OFFER granted technology")
	}
	calls := s.RetailRNG.Calls
	resets := s.Nations[1].ResearchOffers.ResetCount
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	n := nationForID(&s, "nation-b")
	if !containsString(n.Advances, "Z") || n.ResearchOffers.ResetCount != resets+1 || n.ResearchTargetID != "A" || n.ResearchProgress != 0 || s.RetailRNG.Calls != calls {
		t.Fatal("gift bypassed shared acquisition/reset chronology", n, s.RetailRNG.Calls, calls)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}
func TestNativeDiplomaticAdvanceCannotOfferUnownedOrAcceptUnfundedRequest(t *testing.T) {
	for _, kind := range []string{"offer-give-advance", "request-give-advance"} {
		t.Run(kind, func(t *testing.T) {
			s := diplomaticAdvanceFixture(t)
			c := fixtureCommand()
			c.Type = CommandProposeAgreement
			c.Payload = json.RawMessage(`{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"` + kind + `","advance_id":"A"}`)
			before, _ := CanonicalStateJSON(s)
			next, _, _, err := Apply(s, c, s.Rules, fixtureSources())
			if kind == "offer-give-advance" {
				if err == nil {
					t.Fatal("fake sender OFFER became foreign ownership intelligence")
				}
			} else {
				if err != nil {
					t.Fatal("REQUEST inspected receiver private ownership at proposal", err)
				}
				s = next
				c.Type = CommandRespondAgreement
				c.ActorPlayerID = "player-b"
				c.Payload = json.RawMessage(`{"proposal_id":"dip:1:2:1","accept":true}`)
				before, _ = CanonicalStateJSON(s)
				if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
					t.Fatal("accepted unowned request manufactured technology")
				}
			}
			after, _ := CanonicalStateJSON(s)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected transfer mutated caller")
			}
		})
	}
}
