package engine

import (
	"bytes"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// World::EnvIsLand/Water/Mountain/Space read retained Cell::m_env, not
// a newly reconstructed terrain domain. CalcMovementType is an actual callback.
func sourceEnvironmentGetterFixture(t *testing.T) State {
	t.Helper()
	s := nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: TerrainPlains, Movement: rules.NativeMoveLand}}, Improvements: []rules.NativeConnectivityImprovement{}}
		rt.Movement.Terrains = []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainLand}}}
		rt.TerrainImprovements = nil
	})
	rt := mustNativeRuntime(t, s)
	for _, tile := range s.Tiles {
		if err := RecalculateSourceCellEnvironment(&s, rt, tile.ID); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestSourceCellEnvironmentGetterReadsActualRetainedCacheWithoutMinting(t *testing.T) {
	s := sourceEnvironmentGetterFixture(t)
	// Actual ConvertToShallow mutation changes the retained environment without
	// changing the base terrain identity; the getter must not reconstruct LAND.
	if err := setSourceCellEnvironment(&s, 0, rules.NativeMoveSea|rules.NativeMoveShallowWater, true); err != nil {
		t.Fatal(err)
	}
	// Settle does not ask about trade membership; unrelated routes cannot force
	// this read to reconstruct or reject the actual known movement bits.
	s.TradeRoutes = []TradeRoute{{ID: "unrelated"}}
	before, _ := CanonicalStateJSON(s)
	env, err := SourceCellEnvironment(s, "t0")
	if err != nil || env.Movement != rules.NativeMoveSea|rules.NativeMoveShallowWater || !env.CanalTunnelCleared {
		t.Fatal(env, err)
	}
	env.Movement = 0
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("read minted/mutated source cache")
	}
	s.TradeRoutes = nil
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	env, err = SourceCellEnvironment(restored, "t0")
	if err != nil || !env.CanalTunnelCleared || env.Movement != rules.NativeMoveSea|rules.NativeMoveShallowWater {
		t.Fatal(env, err)
	}
	cloned := cloneStateForNormalization(s)
	cloned.Tiles[0].NativeEnvironment.Movement = 0
	if s.Tiles[0].NativeEnvironment.Movement == 0 {
		t.Fatal("trial aliases retained cache")
	}
}

func TestSourceCellEnvironmentGetterZeroKnownMissingAndMalformedUnknown(t *testing.T) {
	s := sourceEnvironmentGetterFixture(t)
	if err := setSourceCellEnvironment(&s, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	env, err := SourceCellEnvironment(s, "t0")
	if err != nil || env.Movement != 0 {
		t.Fatal("known zero lost", env, err)
	}
	for _, name := range []string{"missing", "tile", "terrain", "pins", "version", "bits", "profile"} {
		t.Run(name, func(t *testing.T) {
			trial := cloneStateForNormalization(s)
			switch name {
			case "missing":
				trial.Tiles[0].NativeEnvironment = nil
			case "tile":
				trial.Tiles[0].NativeEnvironment.TileID = "other"
			case "terrain":
				trial.Tiles[0].NativeEnvironment.TerrainID = "other"
			case "pins":
				trial.Tiles[0].NativeEnvironment.RulesHash = "other"
			case "version":
				trial.Tiles[0].NativeEnvironment.Version = "future"
			case "bits":
				trial.Tiles[0].NativeEnvironment.Movement = 1 << 31
			case "profile":
				trial.Rules = fixtureState().Rules
			}
			if _, err := SourceCellEnvironment(trial, "t0"); err == nil {
				t.Fatal("unknown cache was reconstructed/admitted")
			}
		})
	}
	if _, err := SourceCellEnvironment(s, "missing"); err == nil {
		t.Fatal("absent tile known")
	}
}

func TestRetainedEnvironmentGetterRejectsRepeatedTilesEnvelope(t *testing.T) {
	s := sourceEnvironmentGetterFixture(t)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	forged := append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"tiles":[]}`)...)
	if _, err := DecodeCanonicalStateJSON(forged); err == nil {
		t.Fatal("repeated tiles erased retained source environment")
	}
}
