package rules

import (
	"strings"
	"testing"
)

func TestOriginalOrderTypedProjectionRejectsForgedSchemaFieldsAndIsOwned(t *testing.T) {
	catalog, err := CompileOriginalOrders([]byte(originalOrdersFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*OriginalOrderCatalog){
		func(c *OriginalOrderCatalog) { c.SchemaVersion = "future" },
		func(c *OriginalOrderCatalog) { c.SchemaSHA256 = strings.Repeat("0", 64) },
		func(c *OriginalOrderCatalog) { c.SourceSHA256 = "invalid" },
		func(c *OriginalOrderCatalog) { c.Records[0].Kind = "Unit" },
		func(c *OriginalOrderCatalog) { c.Records[1].ID = c.Records[0].ID },
		func(c *OriginalOrderCatalog) { c.Records[1].Fields[0].Values[0] = "0250" },
	} {
		copy, err := CompileOriginalOrders([]byte(originalOrdersFixture))
		if err != nil {
			t.Fatal(err)
		}
		change(&copy)
		if _, err := ProjectOriginalOrders(copy); err == nil {
			t.Fatal("forged/noncanonical typed original order catalog admitted")
		}
	}
	first, err := ProjectOriginalOrders(catalog)
	if err != nil {
		t.Fatal(err)
	}
	first[1].UnitPretest[0] = "mutated"
	first[1].TargetPretest[0] = "mutated"
	*first[1].Range = 99
	second, err := ProjectOriginalOrders(catalog)
	if err != nil || second[1].UnitPretest[0] != "CanCreateFranchise" || second[1].TargetPretest[0] != "EnemyCity" || *second[1].Range != 1 {
		t.Fatal("order projection aliases admitted source/catalog values")
	}
}
