package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// CityDefenderBonus exposes only an owner's current exact native effective
// building/government bonus. It is not a combat percentage or foreign building
// census. Missing legacy pins, government, effective records or unsafe sums
// remain nil; known zero remains an explicit owned pointer.
func (i *Inspector) CityDefenderBonus(cityID, actor string) *float64 {
	if i == nil || actor == "" || i.runtime == nil {
		return nil
	}
	index, known := i.cities[cityID]
	if !known {
		return nil
	}
	city := i.state.Cities[index]
	if city.OwnerID != actor {
		return nil
	}
	nationID := nationForPlayer(i.state, actor)
	governmentID := ""
	for _, nation := range i.state.Nations {
		if nation.ID == nationID {
			governmentID = nation.GovernmentID
			break
		}
	}
	if governmentID == "" {
		return nil
	}
	government, known := i.runtime.Government(governmentID)
	if !known || government.OriginalDefense == nil {
		return nil
	}
	if i.runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		effective, err := cellEffectiveCombatBuildings(i.state, city, i.runtime)
		if err != nil {
			return nil
		}
		bonus, known, err := rules.OriginalCityDefenderBonus(government, effective)
		if err != nil || !known {
			return nil
		}
		return &bonus
	}
	seen := make(map[string]bool)
	effective := make([]rules.RuntimeProduction, 0, len(city.Buildings))
	add := func(id string) bool {
		if seen[id] {
			return true
		}
		definition, exists := i.runtime.ProductionDefinition(id)
		if !exists || definition.Kind != ProductionBuilding {
			return false
		}
		for _, advance := range definition.ObsoleteBy {
			if isObsoleteForPlayer(i.state, actor, city.Obsolete, advance) {
				seen[id] = true
				return true
			}
		}
		seen[id] = true
		effective = append(effective, definition)
		return true
	}
	for _, building := range city.Buildings {
		if isObsoleteForPlayer(i.state, actor, city.Obsolete, building.ObsoletedBy) {
			continue
		}
		if !add(building.ID) {
			return nil
		}
	}
	for _, wonder := range i.state.Wonders {
		if !wonderAppliesToPlayer(i.state, wonder, actor) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == EffectBuildingEverywhere && effect.ID != "" {
				if !add(effect.ID) {
					return nil
				}
			}
		}
	}
	bonus, known, err := rules.OriginalCityDefenderBonus(government, effective)
	if err != nil || !known {
		return nil
	}
	return &bonus
}
