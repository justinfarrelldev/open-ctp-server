package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestCellNoncombatPolicyCompleteImportedRoster(t *testing.T) {
	// Bundled data omits Abolitionist's Civilian flag (9+7); the selected
	// installation has10+6. BOTH must bind the same complete16-record policy.
	type installation struct {
		path                   string
		civilians, specialists int
	}
	directories := []installation{{filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"), 9, 7}}
	if root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"); root != "" {
		directories = append(directories, installation{filepath.Join(root, "ctp2_data", "default", "gamedata"), 10, 6})
	}
	want := []string{"UNIT_ABOLITIONIST", "UNIT_CLERIC", "UNIT_CORPORATE_BRANCH", "UNIT_DIPLOMAT", "UNIT_EMPATHIC_DIPLOMAT", "UNIT_LAWYER", "UNIT_SEA_ENGINEER", "UNIT_SETTLER", "UNIT_TELEVANGELIST", "UNIT_URBAN_PLANNER", "UNIT_CYBER_NINJA", "UNIT_ECO_RANGER", "UNIT_ECO_TERRORIST", "UNIT_INFECTOR", "UNIT_SLAVER", "UNIT_SPY"}
	sort.Strings(want)
	for _, directory := range directories {
		t.Run(directory.path, func(t *testing.T) {
			db, err := LoadRetailRulesFromDirectory(directory.path)
			if err != nil {
				t.Fatal(err)
			}
			runtime := ProjectRetailRuntime(db)
			var got []string
			civilians, specialists := 0, 0
			for _, unit := range runtime.Units {
				eligible, known := unit.CellNoncombatOverrun()
				if !known {
					t.Fatal("imported source class unavailable", unit.ID)
				}
				if !eligible {
					continue
				}
				got = append(got, unit.ID)
				if unit.Attack != 0 || unit.Defense != 10 || unit.Ranged != 0 {
					t.Fatal("source noncombat stats changed", unit.ID)
				}
				if unit.OriginalClass.Civilian {
					civilians++
				} else if unit.IsSpecialForces && unit.Role == "UNIT_CATEGORY_SPECIAL" {
					specialists++
				} else {
					t.Fatal("unbound noncombat policy", unit.ID)
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(want, got) || civilians != directory.civilians || specialists != directory.specialists {
				t.Fatal("incomplete/overbroad imported policy", got, civilians, specialists)
			}
		})
	}
}

func TestCellNoncombatPolicyDefensiveMilitaryLifecycleAndUnknownExclusions(t *testing.T) {
	for _, kind := range []string{"defensive", "ranged", "transport", "trader", "city", "unprofiled-transport", "unprofiled-trader", "unprofiled-city", "unprofiled-defensive", "unknown-version"} {
		t.Run(kind, func(t *testing.T) {
			unit := RuntimeUnitDefinition{Attack: 0, Defense: 10, Role: "UNIT_CATEGORY_SPECIAL", IsSpecialForces: true, OriginalClass: &RuntimeUnitClass{Version: OriginalUnitClassVersion, Civilian: true}}
			switch kind {
			case "defensive", "unprofiled-defensive":
				unit.IsSpecialForces = false
				unit.OriginalClass.Civilian = false
			case "ranged":
				unit.Ranged = 5
			case "transport", "unprofiled-transport":
				unit.TransportCapacity = 1
			case "trader", "unprofiled-trader":
				unit.Effects = []RuntimeStarterEffect{{Kind: "is_trader"}}
			case "city", "unprofiled-city":
				unit.Effects = []RuntimeStarterEffect{{Kind: "has_pop_and_can_build"}}
			case "unknown-version":
				unit.OriginalClass.Version = "future"
			}
			if kind == "unprofiled-transport" || kind == "unprofiled-trader" || kind == "unprofiled-city" || kind == "unprofiled-defensive" {
				unit.OriginalClass = nil
			}
			if eligible, known := unit.CellNoncombatOverrun(); eligible || !known {
				t.Fatal("known military/lifecycle exclusion fell into positive/unknown fallback", eligible, known)
			}
		})
	}
	if eligible, known := (RuntimeUnitDefinition{}).CellNoncombatOverrun(); eligible || known {
		t.Fatal("bare legacy unit invented imported policy")
	}
}
