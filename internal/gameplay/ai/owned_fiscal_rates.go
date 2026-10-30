package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalFiscalPolicy struct {
	hash                 string
	publicWorks, science int
}

func (p *OriginalFiscalPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func CompileOriginalFiscalPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (*OriginalFiscalPolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("fiscal policy needs context/pinned program/strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign original fiscal strategy")
	}
	read := func(key string) (int, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return 0, fmt.Errorf("missing source fiscal %s", key)
		}
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || value < 0 || value > 100 {
			return 0, fmt.Errorf("invalid source fiscal %s", key)
		}
		return int(value), nil
	}
	pw, err := read("PublicWorksPercent")
	if err != nil {
		return nil, err
	}
	science, err := read("SciencePercent")
	if err != nil {
		return nil, err
	}
	return &OriginalFiscalPolicy{hash: program.ContentHash(), publicWorks: pw, science: science}, ctx.Err()
}

type OwnedFiscalDecision struct {
	Known, Done bool
	Command     *Candidate
}

// Source BeginTurn applies PREVIOUS-strategy public works BEFORE science. This
// snapshot bridge does not own the retained strategy/phase boundary. It compares
// actual stored accepted rates, including the shared cap, to avoid repeatedly
// issuing a request100 that always legitimately stores50.
func PlanOwnedFiscalRates(ctx context.Context, input ControllerInput, policy *OriginalFiscalPolicy) (OwnedFiscalDecision, error) {
	var zero OwnedFiscalDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash {
		return zero, fmt.Errorf("foreign original fiscal policy")
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil || p.Diplomacy.FiscalRates == nil {
		return zero, nil
	}
	quote := p.Diplomacy.FiscalRates
	if quote.Version != engine.OwnFiscalRatesVersion || quote.PlayerID != p.ViewerPlayerID || quote.Revision != p.Revision || quote.Turn != p.Turn {
		return zero, fmt.Errorf("unbound/stale owner fiscal quote")
	}
	for _, value := range []*int{quote.SciencePercent, quote.PublicWorksPercent, quote.MaxSciencePercent} {
		if value != nil && (*value < 0 || *value > 100) {
			return zero, fmt.Errorf("invalid owner fiscal percentage")
		}
	}
	if quote.PublicWorksPercent == nil {
		return zero, nil
	}
	command, target, field := engine.CommandSetPublicWorksRate, policy.publicWorks, "public_works_percent"
	if *quote.PublicWorksPercent == policy.publicWorks {
		if quote.SciencePercent == nil || quote.MaxSciencePercent == nil {
			return zero, nil
		}
		effective := min(policy.science, *quote.MaxSciencePercent)
		if *quote.SciencePercent == effective {
			return OwnedFiscalDecision{Known: true, Done: true}, nil
		}
		command, target, field = engine.CommandSetScienceRate, policy.science, "science_percent"
	}
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != command || action.TargetID != strconv.Itoa(target) {
			continue
		}
		var body map[string]*int
		if err := json.Unmarshal(action.Payload, &body); err != nil {
			return zero, fmt.Errorf("ordinary fiscal action body invalid")
		}
		value, present := body[field]
		if !present || value == nil || len(body) != 1 || *value != target || action.EntityID != p.ViewerPlayerID {
			return zero, fmt.Errorf("ordinary fiscal action lost actor/field/value binding")
		}
		return OwnedFiscalDecision{Known: true, Command: &Candidate{Type: command, EntityID: action.EntityID, TargetID: action.TargetID, Payload: append(json.RawMessage(nil), action.Payload...)}}, nil
	}
	return zero, nil
}
