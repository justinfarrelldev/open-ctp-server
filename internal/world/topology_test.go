package world

import (
	"encoding/json"
	"testing"
)

func TestWorldMapShapes(t *testing.T) {
	for _, shape := range []string{"earth", "donut", "flat"} {
		t.Run(shape, func(t *testing.T) {
			input := fixtureGenerationInput()
			input.HostParams.MapShape = shape
			snapshot, _, err := GenerateWorld(input)
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.Config.MapShape != shape {
				t.Fatalf("shape lost: %+v", snapshot.Config)
			}
			raw, _ := json.Marshal(snapshot)
			var restored WorldSnapshot
			if err = json.Unmarshal(raw, &restored); err != nil {
				t.Fatal(err)
			}
			if restored.Config.MapShape != shape {
				t.Fatal("shape lost in JSON")
			}
			_, profile, _, err := validateGenerationInput(input)
			if err != nil {
				t.Fatal(err)
			}
			if profile.wrapX != (shape != "flat") || profile.wrapY != (shape == "donut") {
				t.Fatalf("profile %+v", profile)
			}
		})
	}
	if _, err := NormalizeWorldConfig(WorldConfig{MapShape: "earth-map"}); err == nil {
		t.Fatal("invalid shape accepted")
	}
}
