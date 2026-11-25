package engine

import (
	"context"
	"fmt"
)

// Validate only the author's knowledge when naming an object. In particular,
// a stale foreign city memory must not become a live ownership probe.
func validateDiplomaticTermReference(s State, actor string, p DiplomaticProposal, t DiplomaticTerm) error {
	giver, _ := nativeTermTransferParties(p, t)
	switch nativeTermArgumentType(t.Kind) {
	case "OwnCity", "HisCity":
		id := *t.Argument.CityID
		if giver == actor {
			if c, ok := cityByID(s, id); ok && c.OwnerID == actor {
				return nil
			}
		} else if nativeThreatCityKnown(s, actor, giver, id) {
			return nil
		}
		return fmt.Errorf("diplomatic city not known to author")
	case "ThirdParty":
		third := *t.Argument.PlayerID
		if third == p.FromPlayerID || third == p.ToPlayerID {
			return fmt.Errorf("third party must be distinct")
		}
		rel := relationForPlayers(s, actor, third)
		if rel == nil || !rel.Contact {
			return fmt.Errorf("third party not contacted")
		}
	}
	return nil
}

func enactDiplomaticCountryTerm(s *State, p DiplomaticProposal, t DiplomaticTerm) error {
	giver, recipient := nativeTermTransferParties(p, t)
	switch nativeCommitmentKind(t.Kind) {
	case "give-city":
		return giveDiplomaticCity(s, giver, recipient, *t.Argument.CityID)
	case "reduce-nuclear-weapons":
		return disbandDiplomaticWeapons(s, giver, EffectNuclearAttack, *t.Argument.Percent)
	case "reduce-bio-weapons":
		return disbandDiplomaticWeapons(s, giver, EffectSpecialBioTerror, *t.Argument.Percent)
	case "reduce-nano-weapons":
		return disbandDiplomaticWeapons(s, giver, EffectSpecialCreatePark, *t.Argument.Percent) // DisbandNanoWeapons selects CreateParks.
	case "break-agreement", "honor-military-agreement", "declare-war":
		third := *t.Argument.PlayerID
		if third == giver || third == recipient {
			return fmt.Errorf("invalid third-party target")
		}
		if _, err := nativeProtocolParty(*s, third); err != nil {
			return err
		}
		rel := relationForPlayers(*s, giver, third)
		if rel == nil || !rel.Contact {
			return fmt.Errorf("no contact with diplomatic target")
		}
		if nativeCommitmentKind(t.Kind) == "break-agreement" {
			breakDiplomaticAgreements(s, rel, giver, third)
			return nil
		}
		if HasActiveWonderEffect(*s, third, EffectCloseEmbassies) {
			return fmt.Errorf("diplomatic declaration prevented")
		}
		return setWarStateContext(context.Background(), s, giver, third, true)
	}
	return fmt.Errorf("unsupported diplomatic country term %q", t.Kind)
}

// AgreementMatrix::BreakAgreements leaves ceasefire and pollution intact;
// neither this request nor ending the peace pact itself declares war.
func breakDiplomaticAgreements(s *State, rel *DiplomaticRelation, giver, third string) {
	a, b := sortedPlayers(giver, third)
	for i := range s.DiplomaticProtocol.Pacts {
		pact := &s.DiplomaticProtocol.Pacts[i]
		if pact.A != a || pact.B != b || pact.EndedTurn != nil {
			continue
		}
		switch pact.Kind {
		case "peace":
			rel.Treaty = ""
		case "trade":
			rel.Trade = false
		case "research-pact", "military-pact", "alliance":
		default:
			continue
		}
		turn := s.Phase.Turn
		pact.EndedTurn = &turn
	}
}

func giveDiplomaticCity(s *State, giver, recipient, cityID string) error {
	city, ok := cityByID(*s, cityID)
	if !ok || city.OwnerID != giver {
		return fmt.Errorf("diplomatic city no longer owned")
	}
	for _, u := range s.Units {
		if !u.InSpace && u.TileID == city.TileID {
			return fmt.Errorf("diplomatic city center must be vacant")
		}
	}
	id, err := changeCityOwnerAt(context.Background(), s, recipient, city.TileID, false)
	if err != nil {
		return err
	}
	if id != cityID {
		return fmt.Errorf("diplomatic city not transferred")
	}
	for i := range s.Fog {
		m := &s.Fog[i]
		if (m.PlayerID == giver || m.PlayerID == recipient) && m.TileID == city.TileID && m.CityID == id {
			m.CityOwnerID = recipient
			m.OwnerID = copyMapValue(&recipient)
		}
	}
	return nil
}

func disbandDiplomaticWeapons(s *State, owner, effect string, fraction float64) error {
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	var ids []string
	if s.NativePhysicalOrder != nil {
		ids, err = SourceActorUnitRoster(*s, owner)
		if err != nil {
			return err
		}
	} else {
		for _, u := range s.Units {
			if u.OwnerID == owner {
				ids = append(ids, u.ID)
			}
		}
	}
	weapons := ids[:0]
	for _, id := range ids {
		if u, ok := unitByID(*s, id); ok && hasEffect(u.Effects, effect) {
			weapons = append(weapons, id)
		}
	}
	goal := int(float64(len(weapons)) * (1 - fraction))
	remaining := len(weapons)
	for i := len(weapons) - 1; i >= 0 && remaining > goal; i-- {
		if _, alive := unitByID(*s, weapons[i]); !alive {
			continue
		}
		if err := removeUnitAndCargoContext(context.Background(), s, weapons[i], NativeUnitDeathDisbanded, "", r); err != nil {
			return err
		}
		remaining = 0
		for _, u := range s.Units {
			if u.OwnerID == owner && hasEffect(u.Effects, effect) {
				remaining++
			}
		}
	}
	if effect == EffectNuclearAttack {
		if n := nationForID(s, nationForPlayer(*s, owner)); n != nil && n.NativeParticipant != nil && n.NativeParticipant.MapAnalysis != nil {
			count := int64(remaining)
			n.NativeParticipant.MapAnalysis.OwnNuclearWeapons = &count
		}
	}
	return nil
}
