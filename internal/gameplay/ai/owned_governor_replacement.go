package ai

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// GovernorReplacementQuote is an explicit private exact-state query, not a new
// public DTO default, arbitrary edit permission or command payload authority.
type GovernorReplacementQuote struct {
	Identity ControllerIdentity        `json:"identity"`
	Revision int64                     `json:"revision"`
	Turn     int                       `json:"turn"`
	CityID   string                    `json:"city_id"`
	Options  *engine.ProductionOptions `json:"options"`
}

// PlanOwnedGovernorReplacement consumes an explicit exact owner quote and emits
// ONLY the shared ordinary edit identity. No costs/effects/shields are supplied.
func PlanOwnedGovernorReplacement(ctx context.Context, input ControllerInput, cityID string, decision OriginalGovernorBuildDecision, quote GovernorReplacementQuote) (OwnedGovernorProductionDecision, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return OwnedGovernorProductionDecision{}, err
	}
	if quote.Identity != input.Identity() || quote.Revision != input.Projection.Revision || quote.Turn != input.Projection.Turn || quote.CityID != cityID {
		return OwnedGovernorProductionDecision{}, fmt.Errorf("foreign/stale replacement owner query")
	}
	if quote.Options == nil {
		return OwnedGovernorProductionDecision{}, nil
	}
	return planOwnedGovernorProduction(ctx, input, cityID, decision, quote.Options)
}
func validateGovernorReplacementRequest(ledger GovernorBuildLedger, request GovernorBuildRequest) error {
	if request.Operation == "" {
		if request.Replacement != nil {
			return fmt.Errorf("append acquired replacement authority")
		}
		return nil
	}
	if request.Operation != "edit" || request.Replacement == nil {
		return fmt.Errorf("replacement request lacks exact owner quote")
	}
	quote := request.Replacement
	options := quote.Options
	if quote.Identity != ledger.Identity || quote.CityID != request.CityID || quote.Revision != request.Revision || quote.Turn != request.Turn || options == nil || options.Operation != "replace" || options.Status != "complete" || options.CityID != request.CityID || options.Revision != request.Revision || options.ContentHash != ledger.Identity.RulesHash || len(options.Items) != 1 || !reflect.DeepEqual(options.Items[0], request.Item) {
		return fmt.Errorf("replacement request quote/item/snapshot rebound")
	}
	return nil
}

func replayGovernorBuildRequest(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, request GovernorBuildRequest) (GovernorBuildLedger, error) {
	if request.Operation == "edit" {
		if request.Replacement == nil {
			return GovernorBuildLedger{}, fmt.Errorf("native replacement has no owner quote")
		}
		return TrackGovernorReplacementRequest(ctx, input, ledger, request.CityID, request.CommandID, request.Decision, *request.Replacement)
	}
	return TrackGovernorBuildRequest(ctx, input, ledger, request.CityID, request.CommandID, request.Decision)
}

type GovernorReplacementSource interface {
	GovernorProductionReplacement(context.Context, int64, string, string, int64) (GovernorReplacementQuote, error)
}
