package visibility

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestViewerExposesOwnedStaticOriginalExecutionOrderMetadataWithoutLegacyUpgrade(t *testing.T) {
	catalog, err := rules.CompileOriginalOrders([]byte(`ORDER_FRANCHISE { Gold 250 Move 100 EventName "FranchiseOrder" TargetPretest:EnemyCity UnitPretest_CanCreateFranchise Range 1 }`))
	if err != nil {
		t.Fatal(err)
	}
	orders, err := rules.ProjectOriginalOrders(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "UNIT_TEST", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "UNIT_TEST", Kind: "unit"}}, OrderSchemaVersion: rules.OriginalOrderSchemaVersion, OrderSourceSHA256: catalog.SourceSHA256, Orders: orders}
	state := projectionStateWithRuntime(t, runtime)
	first, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Project(state, "b")
	if err != nil {
		t.Fatal(err)
	}
	if first.Rules == nil || first.Rules.OrderSchemaVersion != rules.OriginalOrderSchemaVersion || !reflect.DeepEqual(first.Rules.Orders, second.Rules.Orders) || len(first.Rules.Orders) != 1 || first.Rules.Orders[0].Gold != 250 {
		t.Fatal("ordinary human/AI viewers did not receive same pinned public order policy")
	}
	first.Rules.Orders[0].UnitPretest[0] = "mutated"
	*first.Rules.Orders[0].Range = 99
	again, err := Project(state, "a")
	if err != nil || again.Rules.Orders[0].UnitPretest[0] != "CanCreateFranchise" || *again.Rules.Orders[0].Range != 1 {
		t.Fatal("viewer mutation corrupted another actor/pin/cache order projection")
	}
	legacy, err := Project(fixtureState(), "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("order_schema_version")) || bytes.Contains(raw, []byte(`"orders"`)) {
		t.Fatal("legacy absent order pins acquired new execution policy")
	}
}
