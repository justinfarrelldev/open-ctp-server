package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// PlanOwnedFiscalRates is a combined snapshot selector. A retained callback must
// instead test only its own current field: prior PW completion cannot rewind,
// and missing later science cannot suppress independently known PW. These are
// the SAME owner quote/action checks, not alternate fiscal mechanics/authority.
func planEarlyCadenceFiscal(ctx context.Context, input ControllerInput, phase EarlyCadencePhase, policy earlyCadencePolicy) (bool, *Candidate, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return false, nil, err
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil || p.Diplomacy.FiscalRates == nil {
		return false, nil, nil
	}
	quote := p.Diplomacy.FiscalRates
	decision, err := earlyFiscalTarget(quote, p.ViewerPlayerID, p.Revision, p.Turn, phase, policy)
	if err != nil || decision.desired == nil {
		return decision.settled, nil, err
	}
	desired, command, field := decision.desired, decision.command, decision.field
	target := strconv.Itoa(*desired)
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return false, nil, err
		}
		if action.Command != command || action.TargetID != target {
			continue
		}
		var body map[string]*int
		if err := decodeStrictControllerJSON(action.Payload, &body); err != nil {
			return false, nil, fmt.Errorf("invalid ordinary fiscal body")
		}
		value, present := body[field]
		if len(body) != 1 || !present || value == nil || *value != *desired || action.EntityID != p.ViewerPlayerID {
			return false, nil, fmt.Errorf("ordinary fiscal action lost actor/field/value binding")
		}
		return true, &Candidate{Type: command, EntityID: action.EntityID, TargetID: action.TargetID, Payload: append(json.RawMessage(nil), action.Payload...)}, nil
	}
	return false, nil, nil
}

type fiscalTarget struct {
	settled        bool
	desired        *int
	command, field string
}

func earlyFiscalTarget(quote *engine.OwnFiscalRatesProjection, actor string, revision int64, turn int, phase EarlyCadencePhase, policy earlyCadencePolicy) (fiscalTarget, error) {
	if quote.Version != engine.OwnFiscalRatesVersion || quote.PlayerID != actor || quote.Revision != revision || quote.Turn != turn {
		return fiscalTarget{}, fmt.Errorf("unbound/stale owner fiscal quote")
	}
	var desired, current *int
	command, field := "", ""
	switch phase {
	case EarlyCadencePublicWorks:
		desired = policy.PublicWorks
		current = quote.PublicWorksPercent
		command = engine.CommandSetPublicWorksRate
		field = "public_works_percent"
	case EarlyCadenceScience:
		desired = policy.Science
		current = quote.SciencePercent
		command = engine.CommandSetScienceRate
		field = "science_percent"
	default:
		return fiscalTarget{}, fmt.Errorf("not an early fiscal callback")
	}
	if desired == nil || current == nil {
		return fiscalTarget{}, nil
	}
	if *desired < 0 || *desired > 100 || *current < 0 || *current > 100 {
		return fiscalTarget{}, fmt.Errorf("invalid source/current fiscal percent")
	}
	effective := *desired
	if phase == EarlyCadenceScience {
		if quote.MaxSciencePercent == nil {
			// Every legal cap admits zero, independent of its exact value.
			if effective != 0 {
				return fiscalTarget{}, nil
			}
		} else if *quote.MaxSciencePercent < 0 || *quote.MaxSciencePercent > 100 {
			return fiscalTarget{}, fmt.Errorf("invalid native/ordinary science cap")
		} else {
			effective = min(effective, *quote.MaxSciencePercent)
		}
	}
	if *current == effective {
		return fiscalTarget{settled: true}, nil
	}
	return fiscalTarget{desired: desired, command: command, field: field}, nil
}
