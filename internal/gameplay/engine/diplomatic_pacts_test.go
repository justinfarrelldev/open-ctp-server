package engine

import (
	"testing"
)

// Execute_Proposal: all seven native pacts are independent matrix slots. Research
// and pollution are not silently aliased to trade/alliance, nor union victory.
func TestNativeDiplomaticResearchAndPollutionPactsAreSeparateActualTerms(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	for n, kind := range []string{"research-pact", "pollution-pact"} {
		id, _ := NativeDiplomaticProposalID(1, 2, uint64(n+1))
		s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"`+kind+`"}`)
		s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
		if !NativeDiplomaticPactActive(s, "player-a", "player-b", kind) {
			t.Fatal("accepted source pact absent", kind)
		}
	}
	if NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") || NativeDiplomaticPactActive(s, "player-a", "player-b", "alliance") {
		t.Fatal("independent pact fabricated unrelated permission")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	for _, kind := range []string{"research-pact", "pollution-pact"} {
		if NativeDiplomaticPactActive(s, "player-a", "player-b", kind) {
			t.Fatal("actual war retained pair pact", kind)
		}
	}
}

// terrainutil_CanPlayerBuildAt uses the actual alliance fact, separately from
// player index/road/Gaia/prerequisite/city/terrain/budget permission gates.
func TestCanonicalAllowsAlliedPublicWorksActualPactAuthority(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			s, p := diplomaticProtocolFixture(t)
			for n := range s.Players {
				s.Players[n].Controller = controller
			}
			var err error
			s, err = InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			if allowed, known := CanonicalAllowsAlliedPublicWorks(s, "player-a", "player-a"); !allowed || !known {
				t.Fatal("own live actor fact unavailable")
			}
			if allowed, known := CanonicalAllowsAlliedPublicWorks(s, "player-a", "player-b"); allowed || !known {
				t.Fatal("known absent alliance fabricated/unavailable")
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
			for n, kind := range []string{"military-pact", "alliance"} {
				id, _ := NativeDiplomaticProposalID(1, 2, uint64(n+1))
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"`+kind+`"}`)
				s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
				if allowed, known := CanonicalAllowsAlliedPublicWorks(s, "player-a", "player-b"); !known || allowed != (kind == "alliance") {
					t.Fatal("wrong pact granted alliance fact", kind, allowed, known)
				}
			}
			raw, _ := CanonicalStateJSON(s)
			s, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			if allowed, known := CanonicalAllowsAlliedPublicWorks(s, "player-b", "player-a"); !allowed || !known {
				t.Fatal("restart/reversed pair lost actual alliance")
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
			if allowed, known := CanonicalAllowsAlliedPublicWorks(s, "player-a", "player-b"); allowed || !known {
				t.Fatal("war-cancelled pact resurrected")
			}
			for _, bad := range []string{"missing", "corrupt", "foreign"} {
				snapshot, _ := canonicalClone(s)
				switch bad {
				case "missing":
					snapshot.DiplomaticProtocol = nil
				case "corrupt":
					snapshot.DiplomaticProtocol.RulesHash = "corrupt"
				case "foreign":
					snapshot.Players = snapshot.Players[:1]
				}
				if allowed, known := CanonicalAllowsAlliedPublicWorks(snapshot, "player-a", "player-b"); allowed || known {
					t.Fatal("unavailable authority granted positive/negative proof", bad)
				}
			}
		})
	}
}

func TestNativeDeclarationClosesOnlyBilateralEmbassies(t *testing.T) {
	s := fullNativeTermsFixture(t)
	addReciprocalEmbassies(&s, "player-a", "player-b")
	a := nationForID(&s, nationForPlayer(s, "player-a"))
	a.Embassies = append(a.Embassies, "other")
	setWarState(&s, "player-a", "player-b", true)
	if HasEffectiveEmbassyWith(s, "player-a", "player-b") || HasEffectiveEmbassyWith(s, "player-b", "player-a") || !containsString(a.Embassies, "other") {
		t.Fatal("declaration left bilateral embassy access or removed unrelated access")
	}
}
