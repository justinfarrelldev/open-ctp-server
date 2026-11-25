package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ProductionTurnBaseline is recorded only at actual birth/owner begin. It is
// neither a client-authored amount nor an inferred migration of prior progress.
type ProductionTurnBaseline struct {
	Version   string `json:"version"`
	OwnerID   string `json:"owner_id"`
	RulesHash string `json:"rules_hash"`
	Turn      int    `json:"turn"`
	Category  string `json:"category"`
	Stock     int    `json:"stock"`
}

func (p *ProductionTurnBaseline) UnmarshalJSON(raw []byte) error {
	type plain ProductionTurnBaseline
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return fmt.Errorf("invalid production baseline: %w", err)
	}
	if !validProductionTurnBaseline((*ProductionTurnBaseline)(&next)) {
		return fmt.Errorf("invalid production baseline")
	}
	*p = ProductionTurnBaseline(next)
	return nil
}
func validProductionTurnBaseline(p *ProductionTurnBaseline) bool {
	return p != nil && p.Version == rules.ProductionQueuePolicyVersion && p.OwnerID != "" && aiHashValid(p.RulesHash) && p.Turn > 0 && p.Stock >= 0 && p.Stock <= math.MaxInt32 && productionBaselineCategory(p.Category)
}
func productionBaselineCategory(category string) bool {
	switch category {
	case "", ProductionUnit, ProductionBuilding, ProductionWonder, ProductionCapitalization, ProductionInfrastructure:
		return true
	}
	return false
}
func sourceProductionQueuePolicy(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.ProductionQueuePolicy != nil && runtime.ProductionQueuePolicy.Version == rules.ProductionQueuePolicyVersion
}
func validateProductionBaselines(s State, prepared *stateValidationRules) error {
	for _, city := range s.Cities {
		p := city.ProductionBaseline
		if p == nil {
			continue
		}
		runtime, err := validationRuntime(s, prepared, false)
		if err != nil {
			return err
		}
		if !sourceProductionQueuePolicy(runtime) || !validProductionTurnBaseline(p) || p.OwnerID != city.OwnerID || p.RulesHash != s.Rules.ContentHash || p.Turn > s.Phase.Turn {
			return fmt.Errorf("invalid production baseline binding")
		}
	}
	return nil
}
func recordProductionTurnBaseline(s *State, city *City, runtime *rules.RuntimeRules) error {
	if !sourceProductionQueuePolicy(runtime) {
		return nil
	}
	category := ""
	if len(city.Queue) > 0 {
		category = city.Queue[0].Kind
	}
	stock := city.StoredProduction
	if city.PaidRush != nil {
		// A blocked begin can leave funded shields committed to a different
		// operation. They are not stock a later category change can restore.
		stock -= city.PaidRush.FundedProduction
	}
	next := &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: city.OwnerID, RulesHash: s.Rules.ContentHash, Turn: s.Phase.Turn, Category: category, Stock: stock}
	if !validProductionTurnBaseline(next) {
		return fmt.Errorf("production beginning stock/category is unavailable")
	}
	city.ProductionBaseline = next
	return nil
}

// A whole-list edit represents InsertBefore/Remove/MoveNode, not the distinct
// ChangeCurrentlyBuildingItem call. Only the latter uses the beginning baseline.
func productionEditOperation(s State, city City, payload EditProductionPayload, runtime *rules.RuntimeRules) (bool, error) {
	selected := sourceProductionQueuePolicy(runtime)
	if payload.QueueVersion != "" && (!selected || payload.QueueVersion != rules.ProductionQueuePolicyVersion) {
		return false, productionFailure("queue_version", "unsupported production queue version")
	}
	switch payload.Operation {
	case "", "list":
		return false, nil
	case "change-current":
		if !selected || payload.QueueVersion != rules.ProductionQueuePolicyVersion {
			return false, productionFailure("queue_version", "current-item replacement requires selected queue version")
		}
		p := city.ProductionBaseline
		if !validProductionTurnBaseline(p) || p.OwnerID != city.OwnerID || p.RulesHash != s.Rules.ContentHash || p.Turn != s.Phase.Turn {
			return false, productionFailure("queue_baseline", "current-item replacement requires actual current owner-begin baseline")
		}
		expected := len(city.Queue)
		if expected == 0 {
			expected = 1
		}
		if len(payload.Entries) != expected || payload.Entries[0].EntryID != "" || payload.Entries[0].ItemID == "" {
			return false, productionFailure("queue_shape", "current-item replacement changes only the head")
		}
		for i := 1; i < len(city.Queue); i++ {
			if payload.Entries[i].EntryID != city.Queue[i].EntryID || payload.Entries[i].ItemID != "" {
				return false, productionFailure("queue_shape", "current-item replacement must retain the exact tail")
			}
		}
		return true, nil
	default:
		return false, productionFailure("queue_operation", "unsupported production queue operation")
	}
}
func replacementProductionStock(city City, item ProductionItem, runtime *rules.RuntimeRules) (int, error) {
	if item.Kind == ProductionCapitalization || item.Kind == ProductionInfrastructure {
		return 0, nil
	}
	baseline := city.ProductionBaseline
	if !validProductionTurnBaseline(baseline) {
		return 0, productionFailure("queue_baseline", "production beginning stock is unavailable")
	}
	if item.Kind == baseline.Category {
		return baseline.Stock, nil
	}
	value := float64(baseline.Stock) * runtime.ProductionQueuePolicy.RetentionCoefficient()
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > math.MaxInt32 {
		return 0, productionFailure("queue_baseline", "production switch result is unavailable")
	}
	return int(value), nil
}
