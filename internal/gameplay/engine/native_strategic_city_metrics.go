package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Current owner-only source getters, NOT a forecast or historical permission.
// CacheTurn is actual retained callback provenance, never relabelled as Turn.
type NativeStrategicCityMetric struct {
	ID        string                    `json:"id"`
	CacheTurn *int                      `json:"cache_turn"`
	Metrics   NativeCityEconomicMetrics `json:"metrics"`
}
type NativeStrategicCityMetricsObservation struct {
	Version     string                      `json:"version"`
	GameID      int64                       `json:"game_id"`
	PlayerID    string                      `json:"player_id"`
	RulesHash   string                      `json:"rules_hash"`
	CatalogHash string                      `json:"catalog_hash"`
	Revision    int64                       `json:"revision"`
	Sequence    int64                       `json:"sequence"`
	Turn        int                         `json:"turn"`
	Cities      []NativeStrategicCityMetric `json:"cities"`
}

func decodeNativeStrategicMetricObject(raw []byte, fields map[string]any, nullable map[string]bool) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native strategic metrics require closed object")
	}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		target, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown/duplicate native strategic metric field")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !nullable[key] {
			return fmt.Errorf("null native strategic metric field")
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(fields, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return fmt.Errorf("missing native strategic metric field")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing native strategic metric bytes")
	}
	return nil
}
func (p *NativeStrategicCityMetric) UnmarshalJSON(raw []byte) error {
	var next NativeStrategicCityMetric
	var metrics json.RawMessage
	if err := decodeNativeStrategicMetricObject(raw, map[string]any{"id": &next.ID, "cache_turn": &next.CacheTurn, "metrics": &metrics}, map[string]bool{"cache_turn": true}); err != nil {
		return err
	}
	m := &next.Metrics
	fields := map[string]any{"value": &m.Value, "gross_production": &m.GrossProduction, "growth_rate": &m.GrowthRate, "gross_gold": &m.GrossGold, "happiness": &m.Happiness}
	nullable := map[string]bool{}
	for key := range fields {
		nullable[key] = true
	}
	if err := decodeNativeStrategicMetricObject(metrics, fields, nullable); err != nil {
		return err
	}
	*p = next
	return nil
}
func (p *NativeStrategicCityMetricsObservation) UnmarshalJSON(raw []byte) error {
	if len(raw) > MaxAIPhysicalBodyBytes {
		return fmt.Errorf("native strategic metric bytes exceed bound")
	}
	var next NativeStrategicCityMetricsObservation
	fields := map[string]any{"version": &next.Version, "game_id": &next.GameID, "player_id": &next.PlayerID, "rules_hash": &next.RulesHash, "catalog_hash": &next.CatalogHash, "revision": &next.Revision, "sequence": &next.Sequence, "turn": &next.Turn, "cities": &next.Cities}
	if err := decodeNativeStrategicMetricObject(raw, fields, nil); err != nil {
		return err
	}
	if err := ValidateNativeStrategicCityMetrics(next); err != nil {
		return err
	}
	*p = next
	return nil
}

// Structural/transport checks only; the locked source factory still derives
// these values from its SAME canonical prepared input, never a caller digest.
func ValidateNativeStrategicCityMetrics(p NativeStrategicCityMetricsObservation) error {
	if p.Version != rules.NativeStrategicCityMetricsVersion || p.GameID < 1 || !physicalBodyToken(p.PlayerID) || !aiHashValid(p.RulesHash) || !aiHashValid(p.CatalogHash) || p.Revision < 0 || p.Sequence < 0 || p.Turn < 1 || p.Cities == nil || len(p.Cities) > MaxAIPhysicalBodyUnits {
		return fmt.Errorf("invalid native strategic metric identity/cohort")
	}
	ids := map[string]bool{}
	for _, city := range p.Cities {
		if !physicalBodyToken(city.ID) || ids[city.ID] || city.CacheTurn != nil && (*city.CacheTurn < 0 || *city.CacheTurn > p.Turn) {
			return fmt.Errorf("invalid native strategic metric city/provenance")
		}
		ids[city.ID] = true
		m := city.Metrics
		for _, v := range []*float64{m.Value, m.GrossProduction, m.GrowthRate, m.GrossGold, m.Happiness} {
			if v != nil && (city.CacheTurn == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || math.Abs(*v) > 1<<53) {
				return fmt.Errorf("invalid native strategic metric scalar")
			}
		}
		for _, v := range []*float64{m.Value, m.GrossProduction, m.GrowthRate, m.GrossGold} {
			if v != nil && (math.Trunc(*v) != *v || *v < math.MinInt32 || *v > math.MaxInt32) {
				return fmt.Errorf("native integer getter outside source bounds")
			}
		}
	}
	return nil
}

// A single cache admission is shared with the existing legacy current getter.
// Reading it never re-runs resources with today's crime/government/terrain.
func (i *Inspector) currentNativeCityMetricCache(ctx context.Context, cityID, actor string) (City, *NativeCityEconomyState, error) {
	if ctx == nil {
		return City{}, nil, fmt.Errorf("native current metrics require context")
	}
	if err := ctx.Err(); err != nil {
		return City{}, nil, err
	}
	if i == nil || i.runtime == nil || i.runtime.NativeEconomy == nil {
		return City{}, nil, nil
	}
	n, known := i.cities[cityID]
	if !known || i.state.Cities[n].OwnerID != actor {
		return City{}, nil, nil
	}
	city := i.state.Cities[n]
	cache := city.NativeEconomy
	if cache == nil || !cache.Evaluated {
		return City{}, nil, nil
	}
	if err := validateNativeCityEconomy(i.state, city, i.runtime); err != nil {
		return City{}, nil, err
	}
	return city, cache, nil
}
func (i *Inspector) OwnNativeStrategicCityMetrics(ctx context.Context, actor string) (*NativeStrategicCityMetricsObservation, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native strategic metrics require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i == nil || i.runtime == nil || i.runtime.NativeStrategicCityMetricsVersion != rules.NativeStrategicCityMetricsVersion || i.state.AIControl == nil {
		return nil, nil
	}
	if _, known := playerByIDValue(i.state, actor); !known {
		return nil, nil
	}
	ids, err := SourceActorCityRoster(i.state, actor)
	if err != nil {
		return nil, err
	}
	out := &NativeStrategicCityMetricsObservation{Version: rules.NativeStrategicCityMetricsVersion, GameID: i.state.AIControl.GameID, PlayerID: actor, RulesHash: i.state.Rules.ContentHash, CatalogHash: i.state.AIControl.CatalogHash, Revision: i.state.Revision, Sequence: i.state.EventSequence, Turn: i.state.Phase.Turn, Cities: make([]NativeStrategicCityMetric, 0, len(ids))}
	for _, id := range ids {
		_, cache, err := i.currentNativeCityMetricCache(ctx, id, actor)
		if err != nil {
			return nil, err
		}
		city := NativeStrategicCityMetric{ID: id}
		if cache != nil {
			turn := cache.Turn
			growth, gold, happy := float64(cache.GrowthRate), float64(cache.GrossGold), cache.Happiness
			city.CacheTurn = &turn
			city.Metrics.GrowthRate, city.Metrics.GrossGold, city.Metrics.Happiness = &growth, &gold, &happy
			// Only the actual source prepass can certify production. Older numeric
			// caches never gain knownness from a query or missing infection profile.
			if nativeCityInfectionEnabled(i.runtime) && cache.ProductionKnown {
				metrics, err := i.OwnNativeCityMetrics(ctx, id, actor)
				if err != nil {
					return nil, err
				}
				if metrics != nil {
					city.Metrics.GrossProduction, city.Metrics.Value = metrics.GrossProduction, metrics.Value
				}
			}
		}
		if i.runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
			// Map precedes GDP/CityBegin. GetValue is a raw source asset/current
			// shields+trade getter, not a forecast or proof of later collection.
			city.Metrics.Value = nil
			index, known := i.cities[id]
			if !known {
				return nil, ErrNativeSourceFrameUnavailable
			}
			actual := i.state.Cities[index]
			if actual.NativeEconomy != nil && actual.NativeEconomy.TurnState != nil {
				value, err := SourceOwnedCityAnalysisValue(ctx, i.state, actor, id, i.runtime)
				if err != nil {
					return nil, err
				}
				number, turn := float64(value), actual.NativeEconomy.Turn
				city.Metrics.Value, city.CacheTurn = &number, &turn
			}
		}
		out.Cities = append(out.Cities, city)
	}
	if err := ValidateNativeStrategicCityMetrics(*out); err != nil {
		return nil, err
	}
	return out, ctx.Err()
}
