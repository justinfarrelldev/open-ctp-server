package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const NativeCityOrderVersion = "ctp2-source-owned-city-list-v1"

// BeginOrderedSettlementCityHistory establishes source city-list order only at
// a genuinely empty own roster. A sorted nonempty snapshot is NOT a baseline.
func BeginOrderedSettlementCityHistory(ctx context.Context, input ControllerInput, base SettlementMemory) (SettlementEventMemory, error) {
	memory, err := BeginSettlementCityHistory(ctx, input, base)
	if err != nil {
		return SettlementEventMemory{}, err
	}
	if len(base.Cities) != 0 {
		return SettlementEventMemory{}, fmt.Errorf("native city order needs an observed empty owner baseline")
	}
	memory.CityOrderVersion = NativeCityOrderVersion
	return memory, nil
}
func validateNativeCityOrder(ctx context.Context, memory SettlementEventMemory) error {
	if memory.CityOrderVersion == "" {
		if len(memory.CityOrder) != 0 || memory.CityOrderPage != nil {
			return fmt.Errorf("unversioned native city-list metadata")
		}
		return nil
	}
	if memory.CityOrderVersion != NativeCityOrderVersion || len(memory.CityOrder) != len(memory.State.Cities) {
		return fmt.Errorf("unsupported/incomplete native city-list order")
	}
	cities := make(map[string]bool, len(memory.State.Cities))
	for _, city := range memory.State.Cities {
		cities[city.ID] = true
	}
	for _, id := range memory.CityOrder {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !cities[id] {
			return fmt.Errorf("duplicate/missing/foreign ordered own city")
		}
		delete(cities, id)
	}
	if memory.CityOrderPage == nil {
		if len(memory.CityOrder) != 0 {
			return fmt.Errorf("nonempty native city list has no owner chronology")
		}
	} else {
		page := memory.CityOrderPage
		if page.Schema != CityHistoryPageVersion || page.GameID != memory.State.Identity.GameID || page.PlayerID != memory.State.Identity.PlayerID || page.RulesHash != memory.State.Identity.RulesHash || page.CatalogHash != memory.State.Identity.AIHash || page.Next != memory.Cursor || page.ThroughSequence != memory.TargetSequence || page.Complete == memory.Draining || len(page.Cities) > MaxCityHistoryPageEntries {
			return fmt.Errorf("native city-list chronology binding invalid")
		}
	}
	return ctx.Err()
}
func advanceNativeCityOrder(ctx context.Context, order []string, fact engine.AICityObservation) ([]string, error) {
	index := slices.Index(order, fact.CityID)
	switch fact.Kind {
	case engine.AICityCreated, engine.AICityCaptured:
		if index >= 0 {
			return nil, fmt.Errorf("duplicate native city-list acquisition")
		}
		order = append(order, fact.CityID)
	case engine.AICityLost:
		if index < 0 {
			return nil, fmt.Errorf("native city-list loss has no owned slot")
		}
		order = slices.Delete(order, index, index+1)
	case engine.AICityPopulationChanged:
		if index < 0 {
			return nil, fmt.Errorf("native city-list growth has no owned slot")
		}
	default:
		return nil, fmt.Errorf("unknown native city-list event")
	}
	return order, ctx.Err()
}
func retainNativeCityOrderPage(page CityHistoryPage) (*CityHistoryPage, error) {
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	var owned CityHistoryPage
	if err := json.Unmarshal(raw, &owned); err != nil {
		return nil, err
	}
	return &owned, nil
}

// ObservedNativeCityOrder provides an owned source order only after exact own
// history/snapshot reconciliation. Legacy, stale and partial rosters stay unknown.
func ObservedNativeCityOrder(ctx context.Context, input ControllerInput, memory SettlementEventMemory) ([]string, bool, error) {
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return nil, false, err
	}
	if memory.CityOrderVersion == "" || memory.Draining || memory.Cursor != (CityHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) {
		return nil, false, nil
	}
	if err := reconcileSettlementSnapshot(ctx, input, memory.State); err != nil {
		return nil, false, err
	}
	return append([]string{}, memory.CityOrder...), true, ctx.Err()
}
func validateNativeCityOrderCheckpoint(ctx context.Context, input ControllerInput, previous *SettlementEventMemory, next SettlementEventMemory) error {
	if previous == nil {
		if next.CityOrderVersion != "" && (len(next.State.Cities) != 0 || len(next.CityOrder) != 0 || next.CityOrderPage != nil) {
			return fmt.Errorf("native city order checkpoint cannot guess nonempty baseline")
		}
		return nil
	}
	if previous.CityOrderVersion != next.CityOrderVersion {
		return fmt.Errorf("native city order policy cannot rebind saved history")
	}
	if next.CityOrderVersion == "" {
		return nil
	}
	if previous.Cursor == next.Cursor {
		if previous.TargetSequence != next.TargetSequence || previous.Draining != next.Draining || !slices.Equal(previous.CityOrder, next.CityOrder) || !reflect.DeepEqual(previous.CityOrderPage, next.CityOrderPage) {
			return fmt.Errorf("native city order changed without owned history progress")
		}
		return nil
	}
	if next.CityOrderPage == nil {
		return fmt.Errorf("native city order progress needs exact owner page")
	}
	expected, err := ReplaySettlementCityHistory(ctx, input, *previous, *next.CityOrderPage)
	if err != nil {
		return err
	}
	if expected.Cursor != next.Cursor || expected.Draining != next.Draining || expected.TargetSequence != next.TargetSequence || !slices.Equal(expected.CityOrder, next.CityOrder) || !slices.Equal(expected.State.Cities, next.State.Cities) || expected.State.LastRevision != next.State.LastRevision || expected.State.LastTurn != next.State.LastTurn {
		return fmt.Errorf("native city-list progress differs from exact owner replay")
	}
	bounds, err := retail.RestoreEmpireBounds(next.State.Bounds)
	if err != nil {
		return err
	}
	history, err := retail.RestoreEmpireBounds(expected.State.Bounds)
	if err != nil {
		return err
	}
	if history != nil {
		if bounds == nil {
			return fmt.Errorf("native ordered replay discarded historical bounds")
		}
		union, err := bounds.Union(history)
		if err != nil || union.Checkpoint() != bounds.Checkpoint() {
			return fmt.Errorf("native ordered replay lost intermediate owned extents")
		}
	}
	return ctx.Err()
}
