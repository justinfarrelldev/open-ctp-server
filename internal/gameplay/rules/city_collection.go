package rules

import "fmt"

// Optional immutable source table; absence never enables snapshot repair.
const SourceCityCollectionVersion = "ctp2-source-city-terrain-collection-v1"

type RuntimeCityCollection struct {
	Version        string `json:"version"`
	CitySizeSHA256 string `json:"city_size_sha256"`
	MaxWorkers     []int  `json:"max_workers"`
}

func (p *RuntimeCityCollection) UnmarshalJSON(raw []byte) error {
	var next RuntimeCityCollection
	var workers []*int
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "city_size_sha256": &next.CitySizeSHA256, "max_workers": &workers}, "city terrain collection"); err != nil {
		return err
	}
	next.MaxWorkers = make([]int, len(workers))
	for i, value := range workers {
		if value == nil {
			return fmt.Errorf("null source worker threshold")
		}
		next.MaxWorkers[i] = *value
	}
	if err := validateCityCollection(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateCityCollection(p *RuntimeCityCollection) error {
	if p == nil {
		return nil
	}
	if p.Version != SourceCityCollectionVersion || !validOriginalAIHash(p.CitySizeSHA256) || len(p.MaxWorkers) == 0 || len(p.MaxWorkers) > 64 {
		return fmt.Errorf("invalid source city collection table")
	}
	previous := -1
	for _, v := range p.MaxWorkers {
		if v < 0 || v > 2147483647 || v < previous {
			return fmt.Errorf("invalid source worker thresholds")
		}
		previous = v
	}
	return nil
}
func cloneCityCollection(p *RuntimeCityCollection) *RuntimeCityCollection {
	if p == nil {
		return nil
	}
	next := *p
	next.MaxWorkers = append([]int{}, p.MaxWorkers...)
	return &next
}
