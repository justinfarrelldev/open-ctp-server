package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"testing"
)

func TestCountryTermsReduction(t *testing.T) {
	p := DiplomaticProposal{FromPlayerID: "a", ToPlayerID: "b"}
	fraction := 0.4
	for _, family := range []struct{ kind, effect string }{{"nuclear", EffectNuclearAttack}, {"bio", EffectSpecialBioTerror}, {"nano", EffectSpecialCreatePark}} {
		for _, prefix := range []string{"offer", "request"} {
			kind := prefix + "-reduce-" + family.kind + "-weapons"
			t.Run(kind, func(t *testing.T) {
				payer, other := "a", "b"
				if prefix == "request" {
					payer, other = other, payer
				}
				s := State{Units: []Unit{{ID: "first", OwnerID: payer, Effects: []Effect{{Kind: family.effect}}}, {ID: "last", OwnerID: payer, Effects: []Effect{{Kind: family.effect}}}, {ID: "foreign", OwnerID: other, Effects: []Effect{{Kind: family.effect}}}}}
				err := enactNativeDiplomaticTerm(&s, p, DiplomaticTerm{Kind: kind, Argument: &DiplomaticTermArgument{Percent: &fraction}})
				if err != nil || len(s.Units) != 2 || s.Units[0].ID != "first" || s.Units[1].ID != "foreign" {
					t.Fatal(s.Units, err)
				}
			})
		}
	}
}

func TestCountryTermsPiracy(t *testing.T) {
	s := fullNativeTermsFixture(t)
	s.Cities = []City{{ID: "victim", OwnerID: "player-a"}, {ID: "other", OwnerID: "player-b"}}
	s.Armies = []Army{{ID: "pirate", OwnerID: "player-b"}}
	s.TradeRoutes = []TradeRoute{{SourceCityID: "victim", PiratingArmyID: "pirate"}, {SourceCityID: "other", PiratingArmyID: "pirate"}}
	err := enactNativeDiplomaticTerm(&s, DiplomaticProposal{ID: "dip:1:2:1", ProtocolGeneration: 1, FromPlayerID: "player-a", ToPlayerID: "player-b"}, DiplomaticTerm{Kind: "request-stop-piracy"})
	if err != nil || s.TradeRoutes[0].PiratingArmyID != "" || s.TradeRoutes[1].PiratingArmyID != "pirate" || len(s.DiplomaticProtocol.Commitments.Rows) != 1 {
		t.Fatal(s.TradeRoutes, err)
	}
}
func TestCountryTermsMixedShown(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	for _, mode := range []string{"long_turn", "hybrid", "simultaneous"} {
		s.Phase.Mode = mode
		s.Phase.ResolutionLocked = mode != "long_turn"
		s.Policy.Stage = "source-replay-v1"
		if NativeSourceAIProposalRecipient(s) != "recipient" {
			t.Fatal(mode)
		}
	}
	s.Policy.Stage = "planning"
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("locked planning admitted")
	}
}

func TestCountryTermsCityGift(t *testing.T) {
	s := State{Cities: []City{{ID: "gift", TileID: "tile", OwnerID: "a"}}, Tiles: []Tile{{ID: "tile", OwnerID: "a", InfluenceCityID: "gift"}}, Fog: []FogObservation{{PlayerID: "a", TileID: "tile", CityID: "gift", CityOwnerID: "a"}}, Units: []Unit{{ID: "garrison", TileID: "tile", OwnerID: "a"}}}
	id := "gift"
	term := DiplomaticTerm{Kind: "offer-give-city", Argument: &DiplomaticTermArgument{CityID: &id}}
	p := DiplomaticProposal{FromPlayerID: "a", ToPlayerID: "b"}
	if enactNativeDiplomaticTerm(&s, p, term) == nil {
		t.Fatal("occupied gift")
	}
	s.Units = nil
	if err := enactNativeDiplomaticTerm(&s, p, term); err != nil || s.Cities[0].OwnerID != "b" || s.Tiles[0].OwnerID != "b" || s.Fog[0].CityOwnerID != "b" {
		t.Fatal(s.Cities, s.Tiles, s.Fog, err)
	}
}
func TestCountryTermsThirdParty(t *testing.T) {
	s := fullNativeTermsFixture(t)
	idx := 3
	third := "third"
	s.Players = append(s.Players, Player{ID: third, NativeIndex: &idx, Lifecycle: PlayerActive})
	s.DiplomaticProtocol.Policies = append(s.DiplomaticProtocol.Policies, DiplomaticParticipantPolicy{PlayerID: third})
	ensureRelation(&s, "player-b", third).Contact = true
	s.DiplomaticProtocol.Pacts = append(s.DiplomaticProtocol.Pacts, DiplomaticPact{A: "player-b", B: third, Kind: "alliance"}, DiplomaticPact{A: "player-b", B: third, Kind: "pollution-pact"})
	p := DiplomaticProposal{FromPlayerID: "player-a", ToPlayerID: "player-b"}
	term := DiplomaticTerm{Kind: "request-break-agreement", Argument: &DiplomaticTermArgument{PlayerID: &third}}
	if err := enactNativeDiplomaticTerm(&s, p, term); err != nil || NativeDiplomaticPactActive(s, "player-b", third, "alliance") || !NativeDiplomaticPactActive(s, "player-b", third, "pollution-pact") {
		t.Fatal(s.DiplomaticProtocol.Pacts, err)
	}
	term.Kind = "request-honor-military-agreement"
	if err := enactNativeDiplomaticTerm(&s, p, term); err != nil || !playersAtWar(s, "player-b", third) || playersAtWar(s, "player-a", third) {
		t.Fatal(s.Policy.Wars, err)
	}
}

func TestCountryTermsPiracyMotivation(t *testing.T) {
	if !nativeFairOfferMotivation("request-stop-piracy", diplomacy.MotivationFearPiracy) || !(nativeSourceOfferTerms{Kind: "request-stop-piracy"}).valid() {
		t.Fatal("attributed piracy cannot produce an ordinary stop request")
	}
}

func TestCountryTermsAcceptedPiracyReceipt(t *testing.T) {
	s := fullNativeTermsFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-stop-piracy"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	rows, err := OwnNativeDiplomaticCommitments(s, "player-b")
	if err != nil || len(rows) != 1 || rows[0].PromisorID != "player-a" || rows[0].BeneficiaryID != "player-b" {
		t.Fatal(rows, err)
	}
}
