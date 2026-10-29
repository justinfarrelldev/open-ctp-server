package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRunOriginalExecutionOrdersRequireExplicitRetailAndRejectPostRetailExtensions(t *testing.T) {
	root := localRetailGameDataRoot(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--data-dir", root, "--original-orders"}, &stdout, &stderr); code != 2 {
		t.Fatal("original orders accepted without retail import mode")
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--data-dir", root, "--retail", "--original-orders"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "UnitPretest_CanUpgrade") {
		t.Fatalf("post-retail original-order extension accepted/dropped or wrong admission: code%d %s", code, stderr.String())
	}
}
func TestRunSelectedOriginalOrdersEmitPinnedPublicExecutionMetadata(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("explicit read-only selected installation not configured")
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--data-dir", filepath.Join(root, "ctp2_data", "default", "gamedata"), "--retail", "--original-orders", "--format", "definitions"}, &stdout, &stderr); code != 0 {
		t.Fatalf("selected original-order import code%d %s", code, stderr.String())
	}
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(stdout.Bytes(), &runtime); err != nil {
		t.Fatal(err)
	}
	if runtime.OrderSchemaVersion != rules.OriginalOrderSchemaVersion || len(runtime.Orders) != 45 || runtime.Orders[28].ID != "ORDER_FRANCHISE" || runtime.Orders[28].Gold != 250 {
		t.Fatal("CLI omitted/reordered admitted native execution policy")
	}
}
