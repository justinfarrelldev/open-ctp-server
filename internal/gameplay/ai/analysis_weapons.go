package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ObserveWeapons counts only projected units' public type flags. The own roster
// can be complete; foreign observations never establish an actual complete
// arsenal merely because all currently visible units were classified. Missing
// public types remain unavailable, not zero. Own cargo/space units count once.
func ObserveWeapons(ctx context.Context, projection visibility.Projection) ([]retail.AnalysisWeapons, error) {
	if ctx == nil {
		return nil, fmt.Errorf("weapon observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(projection.ViewerPlayerID) == "" || projection.Rules == nil || len(projection.Players) == 0 || len(projection.Players) > 64 || len(projection.Units) > retail.MaxAnalysisGridCells || len(projection.Rules.Units) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("weapon observation projection is incomplete/oversized")
	}
	result := make([]retail.AnalysisWeapons, 0, len(projection.Players))
	byActor := make(map[string]int, len(projection.Players))
	counts := make([]int64, len(projection.Players))
	known := make([]bool, len(projection.Players))
	for _, player := range projection.Players {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(player.ID) == "" {
			return nil, fmt.Errorf("invalid public weapon actor")
		}
		if _, duplicate := byActor[player.ID]; duplicate {
			return nil, fmt.Errorf("duplicate public weapon actor")
		}
		index := len(result)
		byActor[player.ID] = index
		known[index] = true
		result = append(result, retail.AnalysisWeapons{PlayerID: player.ID})
	}
	if _, exists := byActor[projection.ViewerPlayerID]; !exists {
		return nil, fmt.Errorf("weapon observation viewer is absent")
	}
	definitions := make(map[string]bool, len(projection.Rules.Units))
	work := 0
	for _, definition := range projection.Rules.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if definition.ID == "" {
			return nil, fmt.Errorf("invalid public weapon type")
		}
		if _, duplicate := definitions[definition.ID]; duplicate {
			return nil, fmt.Errorf("duplicate public weapon type")
		}
		if class := definition.OriginalClass; class != nil {
			if class.Version != rules.OriginalUnitClassVersion {
				return nil, fmt.Errorf("unsupported observed weapon type classification")
			}
			definitions[definition.ID] = class.Nuclear
			continue
		}
		if len(definition.Effects) > retail.MaxAnalysisGridWork-work {
			return nil, fmt.Errorf("public weapon classification work exceeds bound")
		}
		work += len(definition.Effects)
		nuclear := false
		for _, effect := range definition.Effects {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if effect.Kind == engine.EffectNuclearAttack {
				nuclear = true
				break
			}
		}
		definitions[definition.ID] = nuclear
	}
	ids := make(map[string]bool, len(projection.Units))
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		actor, exists := byActor[unit.OwnerID]
		if !exists || strings.TrimSpace(unit.ID) == "" || ids[unit.ID] {
			return nil, fmt.Errorf("invalid/duplicate observed weapon unit")
		}
		ids[unit.ID] = true
		nuclear, classified := definitions[unit.TypeID]
		if !classified {
			known[actor] = false
			continue
		}
		if nuclear {
			counts[actor]++
		}
	}
	for index := range result {
		if !known[index] {
			continue
		}
		count := counts[index]
		result[index].NuclearCount = &count
		result[index].Complete = result[index].PlayerID == projection.ViewerPlayerID
	}
	return result, nil
}
