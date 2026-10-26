package world

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const RetailSettingsGeneratorVersion = "ctp2-setup-settings-v5"

// RetailMapSettings uses the original 0..10 slider coordinates. WetDry=0 is
// wet, WarmCold=0 is warm, OceanLand=0 is ocean, and HomoDiverse=10 is
// diverse (PlasmaGen2.cpp roughness), regardless of the misleading internal
// PercentHomogenous name in custommapscreen.cpp.
type RetailMapSettings struct {
	WetDry          int
	WarmCold        int
	OceanLand       int
	IslandContinent int
	HomoDiverse     int
	TradeGoods      int
}

type RetailMapParameters struct {
	Forest, Grass, Plains, Desert  int
	White, Brown, TemperatureRange int
	LandPercent, Richness          int
	Continent, Homogeneity         float64
}

func ParseRetailMapSettings(options []string) (RetailMapSettings, error) {
	s := RetailMapSettings{WetDry: 5, WarmCold: 5, OceanLand: 3, IslandContinent: 5, HomoDiverse: 8, TradeGoods: 5}
	seen := map[string]bool{}
	for _, option := range options {
		key, value, _ := strings.Cut(option, ":")
		if !strings.HasPrefix(key, "map-") {
			continue
		}
		targets := map[string]*int{"map-wet-dry": &s.WetDry, "map-warm-cold": &s.WarmCold, "map-ocean-land": &s.OceanLand, "map-island-continent": &s.IslandContinent, "map-homogeneous-diverse": &s.HomoDiverse, "map-trade-goods": &s.TradeGoods}
		target, ok := targets[key]
		n, err := strconv.Atoi(value)
		if !ok || seen[key] || err != nil || n < 0 || n > 10 {
			return RetailMapSettings{}, fmt.Errorf("invalid or duplicate retail map slider %q (expected integer 0..10)", option)
		}
		*target = n
		seen[key] = true
	}
	return s, nil
}

func retailSettingsForInput(input GenerationInput) (RetailMapSettings, error) {
	var options []string
	if err := json.Unmarshal([]byte(defaultIfEmpty(input.HostParams.RulesJSON, "[]")), &options); err != nil {
		return RetailMapSettings{}, err
	}
	has := func(key string) bool {
		for _, option := range options {
			if strings.HasPrefix(option, key+":") {
				return true
			}
		}
		return false
	}
	if !has("map-wet-dry") && input.HostParams.Wetness != nil {
		options = append(options, fmt.Sprintf("map-wet-dry:%d", (100-*input.HostParams.Wetness)/10))
	}
	if !has("map-warm-cold") {
		cold := 5
		switch input.HostParams.Climate {
		case "cold":
			cold = 10
		case "tropical", "arid":
			cold = 0
		}
		options = append(options, fmt.Sprintf("map-warm-cold:%d", cold))
	}
	return ParseRetailMapSettings(options)
}

func (s RetailMapSettings) Parameters() RetailMapParameters {
	// Preserve C++ integer division: interpolating rounded endpoint percentages
	// instead of these weighted integers changes terrain threshold histograms.
	mix := func(dry, wet, v int) int { return (dry*v + wet*(10-v)) / 10 }
	return RetailMapParameters{Forest: mix(15, 40, s.WetDry), Grass: 30, Plains: mix(50, 20, s.WetDry), Desert: mix(5, 0, s.WetDry), White: mix(30, 5, s.WarmCold), Brown: mix(5, 30, s.WarmCold), TemperatureRange: mix(120, 75, s.WarmCold), LandPercent: 10 + 9*s.OceanLand, Richness: mix(75, 25, s.TradeGoods), Continent: float64(s.IslandContinent) / 10, Homogeneity: 0.9*(float64(s.HomoDiverse)/10) + 0.05}
}

func retailMapProfile(size string, previous mapProfile) mapProfile {
	dimensions := map[string][2]int{"duel": {20, 40}, "small": {26, 52}, "medium": {48, 96}, "large": {64, 128}, "huge": {70, 140}}
	d := dimensions[size]
	previous.width, previous.height = d[0], d[1]
	return previous
}
