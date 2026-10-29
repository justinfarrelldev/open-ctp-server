package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedUnitReadiness struct {
	UnitID, AgentID string
	Cargo           bool
	Ready           retail.GoalDecision
}
type OwnedReadinessObservation struct {
	PlayerID string
	Revision int64
	Turn     int
	Units    []OwnedUnitReadiness
}

// ObserveOwnedSpecialReadiness preserves acting-unit identity, including cargo.
// ArmyData::CargoTestOrder's carrier-readiness substitution (AI-036) is excluded.
// These are current native policy facts, NOT permission to execute from cargo,
// current target legality, gold, or an ordinary command's actual resource cost.
func ObserveOwnedSpecialReadiness(ctx context.Context, projection visibility.Projection) (OwnedReadinessObservation, error) {
	frame, err := ObserveOwnedResources(ctx, projection)
	if err != nil {
		return OwnedReadinessObservation{}, err
	}
	return frame.Readiness, nil
}
func observeOwnedSpecialReadiness(ctx context.Context, frame ownedResourceFrame) (OwnedReadinessObservation, error) {
	roster := frame.roster
	result := OwnedReadinessObservation{PlayerID: roster.PlayerID, Revision: roster.Revision, Turn: roster.Turn}
	for _, agent := range roster.Agents {
		for pass, ids := range [][]string{agent.UnitIDs, agent.CargoIDs} {
			for _, id := range ids {
				if err := ctx.Err(); err != nil {
					return OwnedReadinessObservation{}, err
				}
				unit, ok := frame.own[id]
				if !ok {
					return OwnedReadinessObservation{}, fmt.Errorf("own readiness references missing actual unit")
				}
				entry := OwnedUnitReadiness{UnitID: id, AgentID: agent.Agent.ID, Cargo: pass == 1}
				if frame.nativeActions {
					var used, fought *bool
					if unit.ActionState != nil {
						used, fought = unit.ActionState.UsedSpecial, unit.ActionState.Fought
					}
					ready, known, err := rules.OriginalSpecialReadiness(ctx, unit.FirstMove, unit.Movement, frame.specialCost, used, fought)
					if err != nil {
						return OwnedReadinessObservation{}, err
					}
					entry.Ready = retail.GoalDecision{Value: ready, Known: known}
				}
				result.Units = append(result.Units, entry)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return OwnedReadinessObservation{}, err
	}
	return result, nil
}
