package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Governor::ComputeBestMilitaryReadiness returns the strategy literal. Its
// support-cost comparison has an EMPTY body: never invent an economy-driven
// demobilization branch or require irrelevant support/production knowledge.
// The caller supplies the correctly timed active strategy. In unfinished
// CtpAi::BeginTurn this is still the OLD retained strategy: queued GLOBAL TAIL
// selectors have not run. This bridge does not own that persistent boundary.
type OriginalReadinessPolicy struct {
	hash  string
	level int
}

func (p *OriginalReadinessPolicy) Level() int {
	if p == nil {
		return -1
	}
	return p.level
}
func (p *OriginalReadinessPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func CompileOriginalReadinessPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (*OriginalReadinessPolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("readiness needs context/pinned original program/active strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign original readiness strategy")
	}
	raw, present := strategy.Scalar("ReadinessLevel")
	if !present {
		return nil, fmt.Errorf("missing original strategy readiness")
	}
	level, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("invalid original readiness level")
	}
	configured := int(level)
	selected, err := retail.SelectReadiness(&configured)
	if err != nil {
		return nil, err
	}
	return &OriginalReadinessPolicy{hash: program.ContentHash(), level: selected}, ctx.Err()
}

type OwnedReadinessDecision struct {
	Known     bool
	Readiness string
	Command   *Candidate
}

func PlanOwnedReadiness(ctx context.Context, input ControllerInput, policy *OriginalReadinessPolicy) (OwnedReadinessDecision, error) {
	var zero OwnedReadinessDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash {
		return zero, fmt.Errorf("foreign original readiness policy")
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil || p.Diplomacy.Readiness == "" {
		return zero, nil
	}
	selected, err := retail.SelectReadiness(&policy.level)
	if err != nil {
		return zero, err
	}
	readiness := []string{"peace", "alert", "war"}[selected]
	switch p.Diplomacy.Readiness {
	case "peace", "alert", "war":
	default:
		return zero, fmt.Errorf("unsupported current owned readiness")
	}
	if p.Diplomacy.Readiness == readiness {
		return OwnedReadinessDecision{Known: true, Readiness: readiness}, nil
	}
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != engine.CommandSetReadiness || action.TargetID != readiness {
			continue
		}
		var body struct {
			Readiness string `json:"readiness"`
		}
		if err := decodeStrictControllerJSON(action.Payload, &body); err != nil || body.Readiness != readiness || action.EntityID != p.ViewerPlayerID {
			return zero, fmt.Errorf("ordinary readiness action lost owner/level/body binding")
		}
		return OwnedReadinessDecision{Known: true, Readiness: readiness, Command: &Candidate{Type: engine.CommandSetReadiness, EntityID: action.EntityID, TargetID: readiness, Payload: append(json.RawMessage(nil), action.Payload...)}}, nil
	}
	return zero, nil
}
