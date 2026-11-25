package engine

import (
	"encoding/base64"
	"fmt"
)

const LegacyCellCombatAdmissionVersion = "ctp2-legacy-cell-admission-v1"

// An injective compatibility namespace, NOT a native pool identity or provenance
// token. Collisions with preexisting armies fail; never overwrite/merge an army.
func legacyCellArmyID(unitID string) string {
	return "legacy-cell-army:" + base64.RawURLEncoding.EncodeToString([]byte(unitID))
}

// Versioned whole-aggregate repair is explicit in the eventual cell command and
// its audit payload. No load/read path invokes it. Publish both HP and membership
// only after every identity/history check; no factories, source events or RNG.
func validateLegacyCellCombatAdmission(state *State, version string) error {
	if state == nil || version != LegacyCellCombatAdmissionVersion || state.NativeSourcePreflight || state.NativePhysicalOrder != nil || state.NativeLifecycleJournal != nil {
		return fmt.Errorf("legacy cell admission unavailable")
	}
	if err := validateLegacyCellHealthAdmission(state, LegacyCellHealthVersion); err != nil {
		return err
	}
	reserved := make(map[string]bool, len(state.Armies)+len(state.Units))
	for _, army := range state.Armies {
		reserved[army.ID] = true
	}
	for _, unit := range state.Units {
		if unit.ArmyID != "" || unit.TransportID != "" {
			continue
		}
		id := legacyCellArmyID(unit.ID)
		if reserved[id] {
			return fmt.Errorf("legacy cell army identity collision")
		}
		reserved[id] = true
	}
	return nil
}

func admitLegacyCellCombat(state *State, version string) error {
	if err := validateLegacyCellCombatAdmission(state, version); err != nil {
		return err
	}
	candidate := *state
	candidate.Units = append([]Unit(nil), state.Units...)
	candidate.Armies = append([]Army(nil), state.Armies...)
	if err := admitLegacyCellHealth(&candidate, LegacyCellHealthVersion); err != nil {
		return err
	}
	for n := range candidate.Units {
		unit := &candidate.Units[n]
		if unit.ArmyID != "" || unit.TransportID != "" {
			continue
		}
		id := legacyCellArmyID(unit.ID)
		candidate.Armies = append(candidate.Armies, Army{ID: id, OwnerID: unit.OwnerID, UnitIDs: []string{unit.ID}})
		unit.ArmyID = id
	}
	state.Units, state.Armies = candidate.Units, candidate.Armies
	return nil
}
