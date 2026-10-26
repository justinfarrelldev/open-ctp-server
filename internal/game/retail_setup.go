package game

import (
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

func isRetailSetupOption(option string) bool {
	key, _, _ := strings.Cut(option, ":")
	switch key {
	case "difficulty", "start-age", "bloodlust", "pollution", "barbarian-risk":
		return true
	}
	return strings.HasPrefix(key, "map-")
}

// Bloodlust is the inverse of AlienEndGame, not a conquest-only victory list
// (GameSettings.cpp and spnewgamewindow.cpp). Keep score and diplomacy intact.
func configureRetailGameSettings(runtime *rules.RuntimeRules, options []string) error {
	runtime.RandomPolicy = ctp2rng.Version
	if _, err := world.ParseRetailMapSettings(options); err != nil {
		return fmt.Errorf("%w: %v", errStartingAdvanceSetup, err)
	}
	profiles, err := rules.RetailRiskProfiles()
	if err != nil {
		return err
	}
	riskID := "boring-hordes"
	seen := map[string]bool{}
	bloodlust := false
	var selected []rules.RuntimeVictory
	for _, option := range options {
		key, value, _ := strings.Cut(option, ":")
		switch key {
		case "barbarian-risk":
			if seen[key] {
				return fmt.Errorf("%w: duplicate barbarian risk", errStartingAdvanceSetup)
			}
			seen[key] = true
			riskID = value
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
	for _, profile := range profiles {
		if profile.ID == riskID {
			copy := profile
			runtime.Risk = &copy
		}
	}
	if runtime.Risk == nil {
		return fmt.Errorf("%w: unknown barbarian risk", errStartingAdvanceSetup)
	}
	if len(selected) > 0 {
		runtime.Victory = selected
	}
	runtime.Bloodlust = bloodlust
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
