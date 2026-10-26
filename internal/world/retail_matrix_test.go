package world

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestRetailAllSliderPositionsAndExtremeCombinationsFitEightEmpires(t *testing.T) {
	keys := []string{"map-wet-dry", "map-warm-cold", "map-ocean-land", "map-island-continent", "map-homogeneous-diverse", "map-trade-goods"}
	cases := [][]string{{}}
	for _, key := range keys {
		for v := 0; v <= 10; v++ {
			cases = append(cases, []string{fmt.Sprintf("%s:%d", key, v)})
		}
	}
	for mask := 0; mask < 64; mask++ {
		options := []string{}
		for bit, key := range keys {
			v := 0
			if mask&(1<<bit) != 0 {
				v = 10
			}
			options = append(options, fmt.Sprintf("%s:%d", key, v))
		}
		cases = append(cases, options)
	}
	for _, seed := range []int64{1, 777} {
		for _, options := range cases {
			input := retailSettingsInput()
			input.PlayerOrder = []int64{1, 2, 3, 4, 5, 6, 7, 8}
			input.HostParams.Seed = &seed
			encoded, _ := json.Marshal(options)
			input.HostParams.RulesJSON = string(encoded)
			snapshot, _, err := GenerateWorld(input)
			if err != nil {
				t.Fatalf("seed %d options %v: %v", seed, options, err)
			}
			if len(snapshot.Spawns) != 8 {
				t.Fatalf("requested eight empires but generated %d", len(snapshot.Spawns))
			}
		}
	}
}
