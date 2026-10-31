package rules

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const NativeWorldEcologyVersion = "ctp2-source-world-ecology-v1"

type NativeWorldOzoneBand struct {
	Probability float64 `json:"probability"`
	PhaseBonus  float64 `json:"phase_bonus"`
}
type NativeWarmingTransition struct {
	From        string  `json:"from"`
	To          string  `json:"to"`
	Probability float64 `json:"probability"`
}

// Source database encounter order matters: Change selects the lowest matching
// probability after ONE NextF draw, not a categorical/weighted-choice sampler.
type NativeWorldEcology struct {
	Version          string                    `json:"version"`
	Meridians        []float64                 `json:"meridians"`
	Ozone            []NativeWorldOzoneBand    `json:"ozone"`
	NextToOceanBonus float64                   `json:"next_to_ocean_bonus"`
	NeighborBonus    float64                   `json:"neighbor_bonus"`
	MaxBonus         float64                   `json:"max_bonus"`
	Warming          []NativeWarmingTransition `json:"warming"`
	FloodCoastChance float64                   `json:"flood_coast_chance"`
	RiverLength      int                       `json:"river_length"`
	RiverCellWidth   int                       `json:"river_cell_width"`
	RiverCellHeight  int                       `json:"river_cell_height"`
}

func importNativeWorldEcology(directory string) (*NativeWorldEcology, error) {
	p := &NativeWorldEcology{Version: NativeWorldEcologyVersion, Meridians: []float64{}, Ozone: []NativeWorldOzoneBand{}, Warming: []NativeWarmingTransition{}}
	constants, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		return nil, err
	}
	tokens, err := lexOriginalAI("Const.txt", constants)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{"MERIDIANA": true, "MERIDIANB": true, "MERIDIANC": true, "MERIDIAND": true, "MERIDIANE": true, "MERIDIANF": true, "FLOOD_CHANGES_COAST_TO_WATER_CHANCE": true, "RIVER_LENGTH": true, "RIVER_CELL_WIDTH": true, "RIVER_CELL_HEIGHT": true}
	values := map[string]float64{}
	for n, t := range tokens {
		if !wanted[t.value] {
			continue
		}
		if _, duplicate := values[t.value]; duplicate || n+1 >= len(tokens) || tokens[n+1].line != t.line {
			return nil, fmt.Errorf("missing/duplicate world ecology constant %s", t.value)
		}
		v, e := strconv.ParseFloat(tokens[n+1].value, 64)
		if e != nil {
			return nil, e
		}
		values[t.value] = v
	}
	if len(values) != len(wanted) {
		return nil, fmt.Errorf("incomplete native world ecology constants")
	}
	for _, name := range []string{"MERIDIANA", "MERIDIANB", "MERIDIANC", "MERIDIAND", "MERIDIANE", "MERIDIANF"} {
		v := values[name]
		if v != math.Trunc(v) {
			return nil, fmt.Errorf("noninteger source meridian")
		}
		p.Meridians = append(p.Meridians, float64(float32(v)*float32(.01)))
	}
	p.FloodCoastChance = values["FLOOD_CHANGES_COAST_TO_WATER_CHANCE"]
	for key, target := range map[string]*int{"RIVER_LENGTH": &p.RiverLength, "RIVER_CELL_WIDTH": &p.RiverCellWidth, "RIVER_CELL_HEIGHT": &p.RiverCellHeight} {
		v := values[key]
		if v != math.Trunc(v) || v < 1 || v > 1000000 {
			return nil, fmt.Errorf("invalid integer world ecology constant")
		}
		*target = int(v)
	}
	read := func(name, id string) ([]RetailRawField, error) {
		raw, e := os.ReadFile(filepath.Join(directory, name))
		if e != nil {
			return nil, e
		}
		if len(raw) > 4<<20 {
			return nil, fmt.Errorf("world ecology table too large")
		}
		records, e := ParseRetailRawRecords(name, raw, RetailCatalog{Filename: name, Kind: "native-world-ecology", Prefixes: []string{id}})
		if e != nil {
			return nil, e
		}
		if len(records) != 1 || records[0].ID != id {
			return nil, fmt.Errorf("unexpected world ecology records")
		}
		return records[0].Fields, nil
	}
	ozone, err := read("ozone.txt", "OZONE_TRIGGER")
	if err != nil {
		return nil, err
	}
	keys := []string{"NORTH_POLAR_PROB", "UPPER_NORTH_MERIDIAN_PROB", "LOWER_NORTH_MERIDIAN_PROB", "EQUATORIAL_PROB", "UPPER_SOUTH_MERIDIAN_PROB", "LOWER_SOUTH_MERIDIAN_PROB", "SOUTH_POLAR_PROB"}
	if len(ozone) != len(keys) {
		return nil, fmt.Errorf("incomplete ozone table")
	}
	for n, f := range ozone {
		if f.Key != keys[n] || len(f.Values) != 2 || len(f.Fields) != 0 {
			return nil, fmt.Errorf("invalid ordered ozone band")
		}
		a, e := strconv.ParseFloat(f.Values[0], 64)
		if e != nil {
			return nil, e
		}
		b, e := strconv.ParseFloat(f.Values[1], 64)
		if e != nil {
			return nil, e
		}
		p.Ozone = append(p.Ozone, NativeWorldOzoneBand{Probability: a * float64(float32(.01)), PhaseBonus: b * float64(float32(.01))})
	}
	warming, err := read("gw.txt", "GLOBAL_WARMING_TRIGGER")
	if err != nil {
		return nil, err
	}
	for n, f := range warming {
		if len(f.Fields) != 0 {
			return nil, fmt.Errorf("unexpected warming block")
		}
		if n < 3 {
			keys := []string{"POLLUTION_NEXT_TO_OCEAN", "POLLUTION_NEIGHBOUR_BONUS", "POLLUTION_MAX_BONUS"}
			if f.Key != keys[n] || len(f.Values) != 1 {
				return nil, fmt.Errorf("invalid ordered warming coefficient")
			}
			v, e := strconv.ParseInt(f.Values[0], 10, 32)
			if e != nil {
				return nil, e
			}
			value := float64(float32(v) * float32(.01))
			switch n {
			case 0:
				p.NextToOceanBonus = value
			case 1:
				p.NeighborBonus = value
			case 2:
				p.MaxBonus = value
			}
			continue
		}
		if len(f.Values) != 2 || !strings.HasPrefix(f.Key, "POLLUTION_TILE_") || !strings.HasPrefix(f.Values[1], "POLLUTION_TILE_TO_") {
			return nil, fmt.Errorf("invalid warming transition")
		}
		v, e := strconv.ParseFloat(f.Values[0], 64)
		if e != nil {
			return nil, e
		}
		terrain := func(name string) string {
			if name == "OCEAN" {
				return "TERRAIN_WATER_SHALLOW"
			}
			return "TERRAIN_" + name
		}
		p.Warming = append(p.Warming, NativeWarmingTransition{From: terrain(strings.TrimPrefix(f.Key, "POLLUTION_TILE_")), To: terrain(strings.TrimPrefix(f.Values[1], "POLLUTION_TILE_TO_")), Probability: v * float64(float32(.01))})
	}
	return p, validateNativeWorldEcology(p)
}
func validateNativeWorldEcology(p *NativeWorldEcology) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeWorldEcologyVersion || len(p.Meridians) != 6 || len(p.Ozone) != 7 || len(p.Warming) == 0 || len(p.Warming) > 1000 || p.RiverLength < 1 || p.RiverLength > 1000000 || p.RiverCellWidth < 1 || p.RiverCellWidth > 1000000 || p.RiverCellHeight < 1 || p.RiverCellHeight > 1000000 {
		return fmt.Errorf("invalid native world ecology profile")
	}
	probability := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= -1 && v <= 1 }
	previous := 0.0
	for _, v := range p.Meridians {
		if !probability(v) || v < previous {
			return fmt.Errorf("invalid source meridians")
		}
		previous = v
	}
	for _, v := range p.Ozone {
		if !probability(v.Probability) || !probability(v.PhaseBonus) {
			return fmt.Errorf("invalid ozone probability")
		}
	}
	for _, v := range []float64{p.NextToOceanBonus, p.NeighborBonus, p.MaxBonus, p.FloodCoastChance} {
		if !probability(v) || v < 0 {
			return fmt.Errorf("invalid warming coefficient")
		}
	}
	for _, v := range p.Warming {
		if !validAIName(v.From) || !validAIName(v.To) || !probability(v.Probability) || v.Probability < 0 {
			return fmt.Errorf("invalid warming transition")
		}
	}
	return nil
}
