package ai

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestCombatCandidatesUsePublicOpponentModifier(t *testing.T) {
	p := visibility.Projection{ViewerPlayerID: "own", Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "horse", MountedDefense: &rules.RuntimeMountedDefense{Version: rules.MountedDefenseVersion, IsMounted: true}}, {ID: "pike", TacticalClass: &rules.RuntimeUnitTacticalClass{Version: rules.TacticalClassVersion, Defense: 4}, MountedDefense: &rules.RuntimeMountedDefense{Version: rules.MountedDefenseVersion, BonusAgainstMounted: true, Coefficient: .5}}}}, Tiles: []visibility.TileProjection{{ID: "a"}, {ID: "b", X: 1}}, Units: []visibility.UnitProjection{{ID: "c", ArmyID: "ownarmy", TileID: "a", OwnerID: "own", TypeID: "horse", Attack: 1}, {ID: "p", ArmyID: "enemyarmy", TileID: "b", OwnerID: "enemy", TypeID: "pike", Defense: 999}}}
	got := combatCandidates(p, "own")
	if len(got) != 1 || got[0].Score >= 700 {
		t.Fatal("recognized counter ignored", got)
	}
	p.Units[1].Defense = -999
	p.Units[1].Health = 1000
	if combatCandidates(p, "own")[0].Score != got[0].Score {
		t.Fatal("private opponent stats changed estimate")
	}
	p.Rules.Units[1].MountedDefense = nil
	if combatCandidates(p, "own")[0].Score != 700 {
		t.Fatal("unknown treated as proven counter")
	}
}
