package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
	"sort"
)

// Publicly observed city headers are used only for the governor census bound;
// foreign totals or unseen live city fields never enter the country input.
type LockedGovernmentDecisionInput struct {
	Current        string
	Advances       []string
	Governments    []rules.RuntimeGovernmentDefinition
	ObservedCities int
	OwnCities      []LockedObservedCity
}

type LockedObservedCity struct {
	ID    string
	Stale bool
}

type LockedResearchDecisionInput struct {
	Target  string
	Rules   ResearchChooserRules
	Offers  *NativeResearchOfferCache
	Stops   *OwnResearchStopsProjection
	Players []LockedResearchPlayerIndex
}

type LockedResearchPlayerIndex struct {
	ID        string
	Index     *int
	Barbarian bool
}

func lockedGovernmentInput(n Nation, state State, actor string, observation lockedPolicyObservations, i *Inspector) *LockedGovernmentDecisionInput {
	if n.GovernmentID == "" {
		return nil
	}
	data := &LockedGovernmentDecisionInput{Current: n.GovernmentID, Advances: slices.Clone(n.Advances), Governments: i.GovernmentChooserRules()}
	sort.Strings(data.Advances)
	for _, row := range observation.rows {
		id := state.Tiles[row].ID
		if index, ok := observation.memory[id]; ok && !observation.visible[id] {
			f := state.Fog[index]
			if f.CityID != "" {
				data.ObservedCities++
				if f.CityOwnerID == actor {
					data.OwnCities = append(data.OwnCities, LockedObservedCity{ID: f.CityID, Stale: true})
				}
			}
		}
	}
	for _, city := range state.Cities {
		if observation.visible[city.TileID] {
			data.ObservedCities++
			if city.OwnerID == actor {
				data.OwnCities = append(data.OwnCities, LockedObservedCity{ID: city.ID})
			}
		}
	}
	sort.Slice(data.OwnCities, func(i, j int) bool { return data.OwnCities[i].ID < data.OwnCities[j].ID })
	return data
}

func lockedResearchInput(n Nation, state State, actor string, i *Inspector) *LockedResearchDecisionInput {
	data := &LockedResearchDecisionInput{Target: n.ResearchTargetID, Rules: i.ResearchChooserFor(actor), Offers: SnapshotNativeResearchOffers(n), Stops: i.OwnResearchStops(actor)}
	for _, p := range state.Players {
		data.Players = append(data.Players, LockedResearchPlayerIndex{ID: p.ID, Index: copyMapValue(p.NativeIndex), Barbarian: isBarbarianPlayer(state, p.ID)})
	}
	sort.Slice(data.Players, func(i, j int) bool { return data.Players[i].ID < data.Players[j].ID })
	return data
}
