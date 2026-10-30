package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const GovernorFirstWarPassVersion = "ctp2-source-first-war-city-build-pass-v1"

// A first-war boundary retains this actor's explicitly authorized source clocks.
// This type cannot reconstruct treaty dates from a current war boolean.
type GovernorWarBoundary struct {
	Identity  ControllerIdentity           `json:"identity"`
	Revision  int64                        `json:"revision"`
	Turn      int                          `json:"turn"`
	Facts     retail.FirstWarFacts         `json:"facts"`
	FirstTurn retail.GoalDecision          `json:"first_turn"`
	Projected *visibility.OwnWarProjection `json:"projected,omitempty"`
}

func ObserveGovernorFirstWar(ctx context.Context, input ControllerInput, facts retail.FirstWarFacts) (GovernorWarBoundary, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return GovernorWarBoundary{}, err
	}
	decision, err := retail.AssessFirstTurnOfWar(ctx, facts)
	if err != nil {
		return GovernorWarBoundary{}, err
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return GovernorWarBoundary{}, err
	}
	var owned retail.FirstWarFacts
	if err := json.Unmarshal(raw, &owned); err != nil {
		return GovernorWarBoundary{}, err
	}
	return GovernorWarBoundary{Identity: input.Identity(), Revision: input.Projection.Revision, Turn: input.Projection.Turn, Facts: owned, FirstTurn: decision}, ctx.Err()
}
func validateGovernorWarBoundary(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, boundary *GovernorWarBoundary) error {
	if boundary == nil || boundary.Identity != input.Identity() || boundary.Revision != ledger.CreatedRevision || boundary.Turn != ledger.CreatedTurn {
		return fmt.Errorf("first-war boundary lost source invocation identity/time")
	}
	var decision retail.GoalDecision
	var err error
	if boundary.Projected != nil {
		if input.Projection.Rules.WarHistoryVersion != rules.OriginalWarHistoryVersion || boundary.Facts.SelfOrdinal != 0 || boundary.Facts.Complete || len(boundary.Facts.Clocks) != 0 {
			return fmt.Errorf("projected war boundary mixed/unpinned clock authorities")
		}
		decision, err = assessObservedFirstWar(ctx, boundary.Identity.PlayerID, boundary.Turn, *boundary.Projected)
	} else {
		decision, err = retail.AssessFirstTurnOfWar(ctx, boundary.Facts)
	}
	if err != nil {
		return err
	}
	if !decision.Known || !decision.Value || decision != boundary.FirstTurn {
		return fmt.Errorf("first-war city replacement needs known true source treaty clocks")
	}
	return ctx.Err()
}
func BeginFirstWarGovernorBuildPass(ctx context.Context, input ControllerInput, policy *OriginalGovernorBuildPolicy, demand retail.GovernorDemand, boundary GovernorWarBoundary) (*GovernorBuildLedger, error) {
	data, err := snapshotGovernorCityPolicy(policy)
	if err != nil {
		return nil, err
	}
	return beginGovernorCityPass(ctx, input, data, demand, &boundary)
}
func NextFirstWarGovernorBuild(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, facts *GovernorBuildCityFacts, commandID string) (GovernorCityBuildStep, error) {
	if ledger.CityPass == nil || ledger.CityPass.Version != GovernorFirstWarPassVersion {
		return GovernorCityBuildStep{}, fmt.Errorf("first-war entry requires its explicit source pass")
	}
	return nextGovernorCityBuild(ctx, input, ledger, facts, commandID)
}
