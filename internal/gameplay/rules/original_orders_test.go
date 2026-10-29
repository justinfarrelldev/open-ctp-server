package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

const originalOrdersFixture = `3
ORDER_MOVE { Gold 0 Move 0 EventName "MoveOrder" TargetPretest:MovePosition UnitPretest_None Range 0 }
ORDER_FRANCHISE { Gold 250 Move 100 EventName "FranchiseOrder" TargetPretest:EnemyCity UnitPretest_CanCreateFranchise Range 1 }
ORDER_EMPTY { }
`

func TestOriginalOrderCatalogUsesSeparateReleasedSchemaAndSourceDefaults(t *testing.T) {
	catalog, err := CompileOriginalOrders([]byte(originalOrdersFixture))
	if err != nil {
		t.Fatal(err)
	}
	if catalog.SchemaVersion != OriginalOrderSchemaVersion || len(catalog.Records) != 3 {
		t.Fatalf("original order admission=%+v", catalog)
	}
	if catalog.SchemaSHA256 != "f47645841795046fb7ddca2a2d5e6093ad7efd05e92682e754b2f0b9008573db" {
		t.Fatal("embedded original order schema digest changed")
	}
	source, err := os.ReadFile("../../../ctp2/ctp2_source_code/ctp2_code/gs/newdb/order.cdb")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err == nil {
		sum := sha256.Sum256(source)
		if catalog.SchemaSHA256 != hex.EncodeToString(sum[:]) {
			t.Fatal("order schema is not exact supplied original source")
		}
	}
	projected, err := ProjectOriginalOrders(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if projected[1].ID != "ORDER_FRANCHISE" || projected[1].SourceIndex != 1 || projected[1].Gold != 250 || projected[1].Move != 100 || projected[1].Range == nil || *projected[1].Range != 1 || len(projected[1].UnitPretest) != 1 || projected[1].UnitPretest[0] != "CanCreateFranchise" {
		t.Fatalf("native order coefficients/flags=%+v", projected[1])
	}
	if projected[0].Range == nil || *projected[0].Range != 0 || projected[2].Range != nil || projected[2].Gold != 0 || projected[2].Move != 0 {
		t.Fatal("source absent range versus present zero/default integers lost")
	}
}
func TestSelectedOriginalOrderInstallationAdmission(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("explicit read-only selected installation not configured")
	}
	data, err := os.ReadFile(filepath.Join(root, "ctp2_data", "default", "gamedata", "Orders.txt"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := CompileOriginalOrders(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16271 || catalog.SourceSHA256 != "c126042aeb3446beb03207c372bbce0e757d381c964d7cefe389fbd5405cde02" || len(catalog.Records) != 45 {
		t.Fatal("selected source-order cohort byte/count identity changed; no authenticity claim")
	}
	orders, err := ProjectOriginalOrders(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if orders[0].ID != "ORDER_MOVE" || orders[0].EventName != "" || orders[0].Gold != 0 || orders[0].Move != 100 || orders[0].Range != nil || !orders[0].GLHidden || orders[28].ID != "ORDER_FRANCHISE" || orders[28].Gold != 250 || orders[28].Move != 100 || orders[28].Range == nil || *orders[28].Range != 1 {
		t.Fatalf("literal selected source-order coefficients/ordinals changed: move%+v franchise%+v", orders[0], orders[28])
	}
}

func TestOriginalOrdersRejectUnknownFieldsDuplicateSingletonsMalformedAndOverflow(t *testing.T) {
	for _, data := range []string{
		`ORDER_MOVE { UnknownAbility }`,
		`ORDER_MOVE { Gold 1 Gold 2 }`,
		`ORDER_MOVE { UnitPretest_NotOriginal }`,
		`ORDER_MOVE { TargetPretest:NotOriginal }`,
		`ORDER_MOVE { Gold 2147483648 }`,
		`ORDER_MOVE { Range -1 }`,
		`ORDER_MOVE {} order_move {}`,
		`2
ORDER_MOVE {}`,
		`ORDER_MOVE { EventName "unterminated }`,
	} {
		if _, err := CompileOriginalOrders([]byte(data)); err == nil {
			t.Fatalf("malformed source order admitted: %s", data)
		}
	}
}
