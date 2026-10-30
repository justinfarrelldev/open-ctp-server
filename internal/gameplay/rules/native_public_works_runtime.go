package rules

import "fmt"

// Native metadata is a COMPLETE static catalog; it may not reinterpret an
// unknown improvement/terrain/advance as a known unavailable choice.
func ValidateNativePublicWorksRuntime(runtime RuntimeRules) error {
	p := runtime.NativePublicWorks
	if err := ValidateNativePublicWorks(p); err != nil || p == nil {
		return err
	}
	if len(p.Records) != len(runtime.TerrainImprovements) {
		return fmt.Errorf("native public works catalog closure mismatch")
	}
	improvements := map[string]bool{}
	for _, record := range runtime.TerrainImprovements {
		if record.ID == "" || improvements[record.ID] {
			return fmt.Errorf("duplicate/empty runtime improvement")
		}
		improvements[record.ID] = true
	}
	terrains := map[string]bool{}
	for _, record := range runtime.Movement.Terrains {
		if record.ID == "" || terrains[record.ID] {
			return fmt.Errorf("duplicate/empty runtime terrain")
		}
		terrains[record.ID] = true
	}
	advances := map[string]bool{}
	for _, record := range runtime.Advances {
		if record.ID == "" || advances[record.ID] {
			return fmt.Errorf("duplicate/empty runtime advance")
		}
		advances[record.ID] = true
	}
	for _, record := range p.Records {
		if !improvements[record.ID] {
			return fmt.Errorf("native improvement missing runtime reference")
		}
		if record.TerraformTerrain != "" && !terrains[record.TerraformTerrain] {
			return fmt.Errorf("native terraform target missing terrain")
		}
		for _, terrain := range record.CantBuildOn {
			if !terrains[terrain] {
				return fmt.Errorf("native forbidden terrain missing reference")
			}
		}
		effects := record.Effects
		if record.Default != nil {
			effects = append(append([]NativePublicWorksEffect{}, effects...), *record.Default)
		}
		for _, effect := range effects {
			for _, terrain := range effect.Terrains {
				if !terrains[terrain] {
					return fmt.Errorf("native effect terrain missing reference")
				}
			}
			for _, advance := range effect.ObsoleteAdvances {
				if !advances[advance] {
					return fmt.Errorf("native obsolete advance missing reference")
				}
			}
			if effect.EnableAdvance != "" && !advances[effect.EnableAdvance] {
				return fmt.Errorf("native effect advance missing reference")
			}
		}
	}
	return nil
}
