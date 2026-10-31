package rules

import (
	"fmt"
	"path/filepath"
)

// ProjectRetailRuntimeWithNativeUnitActions is explicit fresh admission. Ordinary
// ProjectRetailRuntime/import pins retain their previous effects/defaults/bytes.
// The actual unit record ID/order must close against the SAME raw source file.
func ProjectRetailRuntimeWithNativeUnitActions(db RetailRules, unitSource []byte) (RuntimeRules, error) {
	profiles, err := CompileOriginalNativeUnitActions(unitSource)
	if err != nil {
		return RuntimeRules{}, err
	}
	if len(profiles) != len(db.Units) {
		return RuntimeRules{}, fmt.Errorf("native action source unit table does not close")
	}
	runtime := ProjectRetailRuntime(db)
	byID := make(map[string]*RuntimeNativeUnitActions, len(profiles))
	for i := range profiles {
		if db.Units[i].ID != profiles[i].UnitID {
			return RuntimeRules{}, fmt.Errorf("native action raw source record order mismatch")
		}
		byID[profiles[i].UnitID] = &profiles[i]
	}
	seen := make(map[string]bool, len(runtime.Units))
	for i, unit := range runtime.Units {
		profile, known := byID[unit.ID]
		if !known || seen[unit.ID] {
			return RuntimeRules{}, fmt.Errorf("native action source unit record/ordinal borrowed")
		}
		seen[unit.ID] = true
		// RuntimeRules' convenience catalog is ID-sorted. This explicit native
		// source path preserves the ACTUAL raw DB ordinal, not that sort index.
		runtime.Units[i].SourceIndex = profile.SourceIndex + 1
		runtime.Units[i].NativeActions = CloneRuntimeNativeUnitActions(profile)
	}
	return runtime, nil
}
func LoadRetailRuntimeWithNativeUnitActions(directory string) (RuntimeRules, error) {
	db, err := LoadRetailRulesWithOriginalOrders(directory)
	if err != nil {
		return RuntimeRules{}, err
	}
	data, err := readOriginalAIFile(filepath.Join(directory, "Units.txt"))
	if err != nil {
		return RuntimeRules{}, err
	}
	return ProjectRetailRuntimeWithNativeUnitActions(db, data)
}
func CloneRuntimeNativeUnitActions(profile *RuntimeNativeUnitActions) *RuntimeNativeUnitActions {
	if profile == nil {
		return nil
	}
	out := *profile
	out.Blocks = make([]RuntimeNativeActionBlock, len(profile.Blocks))
	for i, block := range profile.Blocks {
		out.Blocks[i] = cloneNativeActionBlock(block)
	}
	return &out
}
