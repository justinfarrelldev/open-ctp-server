package rules

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// RetailOrder retains every original UI/policy field in source order while
// exposing admitted typed execution coefficients to the runtime projection.
type RetailOrder struct {
	RuntimeOrderDefinition
	RawFields []RetailRawField `json:"raw_fields"`
}

// LoadRetailRulesWithOriginalOrders is an explicit new admission path. Legacy
// imports intentionally do not read Orders.txt: the bundled post-retail catalog
// contains unsupported original fields, which must neither break old pins nor
// be silently accepted as original execution policy.
func LoadRetailRulesWithOriginalOrders(directory string) (RetailRules, error) {
	result, err := LoadRetailRulesFromDirectory(directory)
	if err != nil {
		return RetailRules{}, err
	}
	result.Orders, result.OrderSourceSHA256, err = loadRetailOrders(filepath.Join(directory, "Orders.txt"))
	if err != nil {
		return RetailRules{}, err
	}
	if len(result.Orders) == 0 {
		return RetailRules{}, fmt.Errorf("strict original execution order catalog is missing")
	}
	return result, nil
}
func loadRetailOrders(path string) ([]RetailOrder, string, error) {
	data, err := readOriginalAIFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", nil
		}
		return nil, "", err
	}
	catalog, err := CompileOriginalOrders(data)
	if err != nil {
		return nil, "", err
	}
	definitions, err := ProjectOriginalOrders(catalog)
	if err != nil {
		return nil, "", err
	}
	result := make([]RetailOrder, 0, len(definitions))
	for index, definition := range definitions {
		result = append(result, RetailOrder{RuntimeOrderDefinition: definition, RawFields: catalog.Records[index].Fields})
	}
	return result, catalog.SourceSHA256, nil
}
func projectRetailOrders(orders []RetailOrder) []RuntimeOrderDefinition {
	if orders == nil {
		return nil
	}
	result := make([]RuntimeOrderDefinition, 0, len(orders))
	for _, order := range orders {
		copy := order.RuntimeOrderDefinition
		copy.TargetPretest = append([]string(nil), copy.TargetPretest...)
		copy.UnitPretest = append([]string(nil), copy.UnitPretest...)
		if copy.Range != nil {
			value := *copy.Range
			copy.Range = &value
		}
		result = append(result, copy)
	}
	return result
}

// ValidateRuntimeOrders admits complete native order flags/ordinals/coefficients
// or explicit legacy absence. An activated original-policy binder must separately
// require presence and close its goal Execute references against this table.
func ValidateRuntimeOrders(version, sourceHash string, orders []RuntimeOrderDefinition) error {
	if version == "" && sourceHash == "" && len(orders) == 0 {
		return nil
	}
	if version != OriginalOrderSchemaVersion || len(orders) == 0 || len(orders) > MaxOriginalOrders || sourceHash != "" && !validOriginalOrderHash(sourceHash) {
		return fmt.Errorf("invalid original order runtime envelope")
	}
	schema, _, err := originalOrderSchema()
	if err != nil {
		return err
	}
	targetDefinition, _ := findAIField(schema.Fields, "TargetPretest")
	targets := make(map[string]bool, len(targetDefinition.Members))
	for _, member := range targetDefinition.Members {
		targets[member] = true
	}
	seen := make(map[string]bool, len(orders))
	for index, order := range orders {
		key := strings.ToLower(order.ID)
		if !validAIName(order.ID) || !strings.HasPrefix(strings.ToUpper(order.ID), "ORDER_") || seen[key] || order.SourceIndex != index || order.Gold < 0 || int64(order.Gold) > math.MaxInt32 || order.Move < 0 || int64(order.Move) > math.MaxInt32 || order.Range != nil && (*order.Range < 0 || int64(*order.Range) > math.MaxInt32) || !utf8.ValidString(order.EventName) || len(order.EventName) > 4096 {
			return fmt.Errorf("invalid original runtime order identity/ordinal/coefficient/event")
		}
		seen[key] = true
		targetSeen := make(map[string]bool)
		for _, target := range order.TargetPretest {
			if !targets[target] || targetSeen[target] {
				return fmt.Errorf("invalid/duplicate original order target pretest")
			}
			targetSeen[target] = true
		}
		unitSeen := make(map[string]bool)
		for _, unit := range order.UnitPretest {
			field, ok := findAIField(schema.Fields, "UnitPretest_"+unit)
			if !ok || field.Name != "UnitPretest_"+unit || field.Type != "flag" || unitSeen[unit] {
				return fmt.Errorf("invalid/duplicate original order unit pretest")
			}
			unitSeen[unit] = true
		}
	}
	return nil
}
