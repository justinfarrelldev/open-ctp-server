package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativeUnitMovementSharedSpecialAndTypeMutationsKeepExactAuthority(t *testing.T) {
	for _, test := range []struct {
		name  string
		apply func(*Unit) error
		want  float64
	}{
		{"special", func(u *Unit) error {
			return spendSpecialMove(u, &rules.RuntimeRules{Constants: rules.RuntimeConstants{SpecialActionMoveCost: 2}, NativeActionContext: &rules.RuntimeNativeActionContext{Version: rules.OriginalNativeActionContextVersion, Floats: map[string]float64{"SPECIAL_ACTION_MOVE_COST": 2}}})
		}, .25},
		{"upgrade", func(u *Unit) error {
			return applyUnitDefinition(u, rules.RuntimeUnitDefinition{ID: "new", Health: 10}, 10)
		}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			unit := Unit{ID: "unit", TypeID: "old", Movement: 2, Health: 10, MaxHealth: 10, NativeHealth: &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: 10}, NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 2.25}}
			if err := test.apply(&unit); err != nil {
				t.Fatal(err)
			}
			if got, err := CurrentUnitMovement(unit); err != nil || got != test.want {
				t.Fatal("shared mutation bypassed exact MP", unit, err)
			}
		})
	}
}
