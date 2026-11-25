package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Retained Player::m_capitol and m_first_city, not inferred from current effects.
// The parent owns actor/nation/rules/birth identity. A missing child is UNKNOWN.
const NativePlayerCapitalVersion = "ctp2-source-player-capital-v1"

type NativePlayerCapitalState struct {
	Version   string `json:"version"`
	CityID    string `json:"city_id"`
	FirstCity bool   `json:"first_city"`
}

func (p *NativePlayerCapitalState) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerCapitalState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativePlayerCapitalVersion || next.FirstCity && next.CityID != "" {
		return fmt.Errorf("invalid source player capital identity")
	}
	*p = NativePlayerCapitalState(next)
	return nil
}
func validateNativePlayerCapital(state State, nation Nation, r *rules.RuntimeRules) error {
	if nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
		return nil
	}
	p := nation.NativeEconomy.CapitalIdentity
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || !nativePipeline(r) || p.Version != NativePlayerCapitalVersion || p.FirstCity && p.CityID != "" {
		return fmt.Errorf("unbound source player capital identity")
	}
	if p.FirstCity && nation.NativeEconomy.CityOrder != nil && len(nation.NativeEconomy.CityOrder.IDs) != 0 {
		return fmt.Errorf("source first-city flag survived actual city insertion")
	}
	if p.CityID != "" {
		city, known := cityByID(state, p.CityID)
		if !known || city.OwnerID != nation.NativeEconomy.OwnerID {
			return fmt.Errorf("source capital is not an actual owned city")
		}
	}
	return nil
}

// All native writers require the actual retained constructor history. A nil
// child never becomes a guessed first-city or an effect-selected capital.
func nativePlayerCapitalTarget(state *State, actor string, r *rules.RuntimeRules) (*Nation, *NativePlayerCapitalState, error) {
	if state == nil || state.NativeSourcePreflight || state.NativePhysicalOrderError != nil || r == nil || r.ContentHash != state.Rules.ContentHash {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
		return nil, nil, fmt.Errorf("%w: actual source capital identity unavailable", ErrNativeSourceTurnCallbacksUnavailable)
	}
	p := nation.NativeEconomy.CapitalIdentity
	if p.Version != NativePlayerCapitalVersion || p.FirstCity && p.CityID != "" {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	return nation, p, nil
}

// Source CityData::SetCapitol3078 chooses the FIRST source DB Capitol record,
// not the canonical definition order/ID. No record is a real source no-building
// result; Player still assigns its city pointer after that loop returns.
func firstNativeCapitolBuilding(r *rules.RuntimeRules) (*rules.RuntimeProduction, error) {
	var selected *rules.RuntimeProduction
	seen := map[int]bool{}
	for _, definition := range r.Production {
		if definition.Kind != ProductionBuilding || !runtimeProductionHasEffect(definition, EffectCapitol) {
			continue
		}
		if definition.OriginalDefense == nil || definition.OriginalDefense.SourceIndex < 1 || definition.OriginalDefense.SourceIndex > 64 {
			return nil, fmt.Errorf("source capitol building DB index unavailable")
		}
		index := definition.OriginalDefense.SourceIndex
		if seen[index] {
			return nil, fmt.Errorf("ambiguous source capitol building DB index")
		}
		seen[index] = true
		if selected == nil || index < selected.OriginalDefense.SourceIndex {
			copy := definition
			selected = &copy
		}
	}
	return selected, nil
}

// Called by the real physical city-array insertion, for births AND captures.
// Source AddCityReferenceToPlayer1607ff assigns the first city once, even if
// no building DB record designates Capitol. Loss does not reset m_first_city.
func registerNativeCapitalCityInsertion(state *State, actor, id string, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil
	}
	nation, p, err := nativePlayerCapitalTarget(state, actor, r)
	if err != nil {
		return err
	}
	if !p.FirstCity {
		return nil
	}
	city, known := cityByID(*state, id)
	if !known || city.OwnerID != actor || nation.NativeEconomy.CityOrder == nil || len(nation.NativeEconomy.CityOrder.IDs) != 1 || nation.NativeEconomy.CityOrder.IDs[0] != id {
		return ErrNativeSourceFrameUnavailable
	}
	building, err := firstNativeCapitolBuilding(r)
	if err != nil {
		return err
	}
	if building != nil {
		found := false
		for _, old := range city.Buildings {
			if old.ID == building.ID {
				found = true
				break
			}
		}
		if !found {
			item := applyRuntimeProductionDefaults(ProductionItem{ID: building.ID, Kind: ProductionBuilding}, r)
			city.Buildings = append(city.Buildings, Building{ID: item.ID, Upkeep: item.Upkeep, ObsoletedBy: item.ObsoletedBy, Effects: item.Effects})
		}
	}
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	next.CapitalIdentity = &NativePlayerCapitalState{Version: NativePlayerCapitalVersion, CityID: id}
	nation.NativeEconomy = next
	return nil
}

// CityData::AddImprovement5629 -> Player::SetCapitol8199. Replacement removes
// only actually BUILT capitol buildings from the old city, not granted effects.
// CTP-CAPITAL-001: re-registering the SAME capital must not destroy its new bit.
func registerNativeCapitalBuilding(state *State, actor, cityID, buildingID string, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil
	}
	definition, known := r.ProductionDefinition(buildingID)
	if !known || definition.Kind != ProductionBuilding {
		return ErrNativeEconomyUnavailable
	}
	if !runtimeProductionHasEffect(definition, EffectCapitol) {
		return nil
	}
	nation, p, err := nativePlayerCapitalTarget(state, actor, r)
	if err != nil {
		return err
	}
	city, known := cityByID(*state, cityID)
	if !known || city.OwnerID != actor {
		return ErrNativeSourceFrameUnavailable
	}
	if p.FirstCity {
		return fmt.Errorf("source capital building predates actual city insertion")
	}
	built := false
	for _, b := range city.Buildings {
		if b.ID == buildingID {
			built = true
			break
		}
	}
	if !built {
		return fmt.Errorf("source capital building has not actually been built")
	}
	if p.CityID != "" && p.CityID != cityID {
		old, known := cityByID(*state, p.CityID)
		if !known || old.OwnerID != actor {
			return ErrNativeSourceFrameUnavailable
		}
		kept, err := nativeBuildingsWithoutCapitols(*old, r)
		if err != nil {
			return err
		}
		old.Buildings = kept
	}
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	next.CapitalIdentity.CityID = cityID
	nation.NativeEconomy = next
	return nil
}

// Resolve all actual built classifications before changing a bit. Effective or
// globally granted buildings are not present in this physical built array.
func nativeBuildingsWithoutCapitols(city City, r *rules.RuntimeRules) ([]Building, error) {
	if city.Buildings == nil {
		return nil, nil
	}
	kept := make([]Building, 0, len(city.Buildings))
	for _, building := range city.Buildings {
		def, known := r.ProductionDefinition(building.ID)
		if !known || def.Kind != ProductionBuilding {
			return nil, ErrNativeEconomyUnavailable
		}
		if !runtimeProductionHasEffect(def, EffectCapitol) {
			kept = append(kept, building)
		}
	}
	return kept, nil
}

// Both RemoveCity/lost-city paths1396/1726 invalidate precisely the actual
// pointer. Remaining cities, capital effects and order do not elect a successor.
func clearNativeCapitalForRemovedCity(state *State, actor, id string) {
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
		return
	}
	if nation.NativeEconomy.CapitalIdentity.CityID != id {
		return
	}
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	next.CapitalIdentity.CityID = ""
	nation.NativeEconomy = next
}
