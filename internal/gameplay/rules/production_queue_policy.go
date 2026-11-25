package rules

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const ProductionQueuePolicyVersion = "ctp2-source-production-queue-v1"

// NativeSourceRushBuyVersion binds a paid front to the native BuyFront callback.
const NativeSourceRushBuyVersion = "ctp2-source-paid-rush-front-v1"

// RuntimeProductionQueuePolicy selects queue-list/current-item semantics for
// an actual supported owner clock. Source facts never grant execution authority.
type RuntimeProductionQueuePolicy struct {
	Version              string  `json:"version"`
	SourceSHA256         string  `json:"source_sha256"`
	ChangePenaltyPercent float64 `json:"change_penalty_percent"`
}

func (p *RuntimeProductionQueuePolicy) UnmarshalJSON(raw []byte) error {
	var next RuntimeProductionQueuePolicy
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "change_penalty_percent": &next.ChangePenaltyPercent}, "production queue policy"); err != nil {
		return err
	}
	if err := validateProductionQueuePolicyFacts(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateProductionQueuePolicyFacts(p *RuntimeProductionQueuePolicy) error {
	if p == nil {
		return nil
	}
	if p.Version != ProductionQueuePolicyVersion || !validOriginalAIHash(p.SourceSHA256) || math.IsNaN(p.ChangePenaltyPercent) || math.IsInf(p.ChangePenaltyPercent, 0) {
		return fmt.Errorf("invalid source production queue policy")
	}
	return nil
}
func validateProductionQueuePolicy(runtime RuntimeRules) error {
	p := runtime.ProductionQueuePolicy
	if p == nil {
		return nil
	}
	if err := validateProductionQueuePolicyFacts(p); err != nil {
		return err
	}
	legacy := runtime.ProductionTimingVersion == OwnerProductionCadenceVersion
	// The selected native callbacks own their production clock; do not run the
	// legacy owner cadence over the same state.
	native := runtime.ProductionTimingVersion == "" && runtime.NativeSourceEventsVersion == NativeSourceEventsVersion && runtime.NativeTurnLifecycleVersion == NativeTurnLifecycleVersion && runtime.NativeController != nil && runtime.NativeController.Version == NativeParticipantLifecycleVersion && runtime.NativeEconomy != nil && runtime.NativeEconomy.Version == NativeEconomyVersionV2 && runtime.NativeEconomy.PipelineVersion == NativeEconomicPipelineV1 && runtime.NativeUnitHealthVersion == NativeUnitHealthVersion
	if runtime.ManagementTimingVersion != OriginalManagementTimingVersion || (!legacy && !native) {
		return fmt.Errorf("production queue policy requires a supported owner-production clock")
	}
	return nil
}

// CompileProductionQueuePolicy captures the exact source Const record.
func CompileProductionQueuePolicy(raw []byte) (*RuntimeProductionQueuePolicy, error) {
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	return compileProductionQueuePolicy(raw, tokens)
}

func compileProductionQueuePolicy(raw []byte, tokens []token) (*RuntimeProductionQueuePolicy, error) {
	var result *RuntimeProductionQueuePolicy
	for index, token := range tokens {
		if !strings.EqualFold(token.value, "CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY") {
			continue
		}
		if result != nil || index+1 >= len(tokens) {
			return nil, fmt.Errorf("ambiguous or missing production-switch penalty")
		}
		penalty, err := strconv.ParseFloat(tokens[index+1].value, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid production-switch penalty: %w", err)
		}
		result = &RuntimeProductionQueuePolicy{Version: ProductionQueuePolicyVersion, SourceSHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), ChangePenaltyPercent: penalty}
		if err := validateProductionQueuePolicyFacts(result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ConstDB.cpp1255-1257 converts loss percentage to a clamped retention
// coefficient. Raw25 means .75 retained, never25x or .25 retained.
func (p *RuntimeProductionQueuePolicy) RetentionCoefficient() float64 {
	return math.Min(1, math.Max(0, 1-p.ChangePenaltyPercent*.01))
}
