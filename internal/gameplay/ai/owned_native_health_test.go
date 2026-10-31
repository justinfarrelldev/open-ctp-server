package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ArmyData::GetArmyStrength explicitly casts each live Current HP to sint32
// before its force product. A living half-HP troop still counts as a member;
// the integer UI ceiling is not this native arithmetic input.
func TestOwnedNativeHealthStrengthUsesExactCurrentThenSourceIntegerCast(t *testing.T) {
	projection := ownArmyFixture()
	projection.Rules.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
	projection.Units[0].Health = 1
	projection.Units[0].NativeHealth = &engine.NativeUnitHealth{Version: engine.NativeUnitHealthVersion, Current: .5}
	projection.Units[1].Health = 3
	projection.Units[1].NativeHealth = &engine.NativeUnitHealth{Version: engine.NativeUnitHealthVersion, Current: 2.25}
	observed, err := ObserveOwnedArmies(context.Background(), projection)
	if err != nil {
		t.Fatal(err)
	}
	if len(observed.Agents) != 1 || observed.Agents[0].Agent.Strength.Attack != 12 || observed.Agents[0].Agent.Strength.Defense != 4 || observed.Agents[0].Agent.Strength.Agents != 2 {
		t.Fatal("owned source strength used rounded compatibility HP", observed)
	}
	projection.Units[0].NativeHealth = nil
	if _, err := ObserveOwnedArmies(context.Background(), projection); err == nil {
		t.Fatal("selected missing exact HP became integer authority")
	}
}
