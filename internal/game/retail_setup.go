package game

import (
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Bloodlust is the inverse of AlienEndGame, not a conquest-only victory list
// (GameSettings.cpp and spnewgamewindow.cpp). Keep score and diplomacy intact.
func configureRetailGameSettings(runtime *rules.RuntimeRules, options []string) error {
	seen := map[string]bool{}
	bloodlust := false
	var selected []rules.RuntimeVictory
	for _, option := range options {
		key, value, _ := strings.Cut(option, ":")
		switch key {
		case "bloodlust", "pollution":
			if seen[key] || value != "on" && value != "off" {
				return fmt.Errorf("%w: invalid or duplicate %s", errStartingAdvanceSetup, key)
			}
			seen[key] = true
			if key == "bloodlust" {
				bloodlust = value == "on"
			} else {
				runtime.PollutionDisabled = value == "off"
			}
		case "victory":
			if value == "" || seen[option] {
				return fmt.Errorf("%w: invalid or duplicate victory", errStartingAdvanceSetup)
			}
			seen[option] = true
			supported := false
			for _, entry := range runtime.Victory {
				supported = supported || entry.ID == value
			}
			if !supported {
				return fmt.Errorf("%w: unsupported victory %q", errStartingAdvanceSetup, value)
			}
			selected = append(selected, rules.RuntimeVictory{ID: value})
		}
	}
	if len(selected) > 0 {
		runtime.Victory = selected
	}
	if bloodlust {
		if seen["victory:science_gaia_controller"] {
			return fmt.Errorf("%w: Bloodlust conflicts with Gaia victory", errStartingAdvanceSetup)
		}
		filtered := make([]rules.RuntimeVictory, 0, len(runtime.Victory))
		for _, entry := range runtime.Victory {
			if entry.ID != "science_gaia_controller" {
				filtered = append(filtered, entry)
			}
		}
		runtime.Victory = filtered
	}
	return nil
}
