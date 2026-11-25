package retail

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ClassifySourceArmyTypes shares the existing observer adapter's source type
// classification with native CTPAgent::Compute_Squad_Class. It neither reads
// foreign state nor creates agents, strength, bids, execution or order authority.
// CharacterizeArmy uses no-argument Unit getters (raw DB stats), not the
// opponent-dependent UnitData combat overload. Legacy integer-only adapters
// retain their captured behavior; selected raw profiles preserve truncation.
func ClassifySourceArmyTypes(ctx context.Context, definitions []rules.RuntimeUnitDefinition) (Class, error) {
	if ctx == nil || len(definitions) == 0 || len(definitions) > MaxAnalysisGridCells {
		return 0, fmt.Errorf("source army class requires bounded actual members")
	}
	facts := AgentClassFacts{}
	nuclear := false
	for _, definition := range definitions {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		p := definition.OriginalClass
		if p == nil || p.Version != rules.OriginalUnitClassVersion || definition.Attack < 0 || definition.Defense < 0 || definition.TransportCapacity < 0 || int64(definition.Attack) > math.MaxInt32 || int64(definition.Defense) > math.MaxInt32 || int64(definition.TransportCapacity) > math.MaxInt32 {
			return 0, fmt.Errorf("source army public class unavailable")
		}
		attack, defense := float64(definition.Attack), float64(definition.Defense)
		if raw := definition.TacticalClass; raw != nil {
			if err := rules.ValidateUnitTacticalClass(raw); err != nil {
				return 0, err
			}
			attack, defense = raw.Attack, raw.Defense
		}
		// The source tests raw attack for Special, but stores sint32 maxima
		// for combat bits. A positive fractional attack is NOT a special unit
		// and still cannot set its truncated attack-class bit.
		facts.Special = facts.Special || !p.VisionStandard || attack <= 0
		facts.CanAttack = facts.CanAttack || int64(attack) > 0
		facts.CanDefend = facts.CanDefend || int64(defense) > 0
		facts.Capture = facts.Capture || p.CanCaptureCity
		facts.ZOC = facts.ZOC || definition.ZOC
		facts.Bombard = facts.Bombard || p.CanBombard
		facts.Sea = facts.Sea || p.SeaMovement
		facts.Transport = facts.Transport || definition.TransportCapacity > 0
		nuclear = nuclear || p.Nuclear
	}
	if nuclear {
		facts.Special = true
		facts.CanAttack, facts.CanDefend, facts.Capture, facts.ZOC, facts.Bombard = false, false, false, false, false
	}
	return AgentClass(facts), nil
}
