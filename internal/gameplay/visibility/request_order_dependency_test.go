package visibility

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Literal selector inventory is a dependency-expansion alarm, not command or
// source authority. New observation readers must trigger renewed source review.
// Update's complete current call graph is separately reviewed/documented: sight,
// terrain/yields/city art/river/native display, never future journey intent.
func TestRetainedOrderObservationReviewedSelectorInventory(t *testing.T) {
	// The native country proof is an execution-only, deny-only reader. Its
	// callback publishes native roots, which remain in the exact comparison;
	// neither it nor its callers produce fog/LOS/tile observation data.
	want := []string{"engine/engine.go:cloneStateForNormalization", "engine/engine.go:normalizeStateWithTileSort", "engine/movement_pruning_preparation.go:prepareMovementOrderValidator", "engine/native_source_neutral_uncertainty.go:nativeSourceIdleWarConsumerFactsWithHistory", "engine/retained_movement.go:applyMovementOrder", "engine/retained_movement.go:cancelMovementForUnit", "engine/retained_movement.go:advanceMovementOrdersForActor", "engine/retained_movement.go:pruneMovementOrders", "engine/retained_movement.go:validateMovementOrders", "visibility/request_update.go:unchangedLocalObservationInputs", "visibility/visibility.go:projectInspectedViewer", "visibility/visibility.go:legalActions"}
	// Refuel and bombardment read the actor's own orders only to decline a
	// second order for that unit. Neither is used by tile/city/fog updates.
	want = append(want, "engine/native_source_refuel.go:nativeSourceRefuelOfferAtCallback", "engine/native_source_bombardment.go:nativeSourceBombardOfferAtCallback")
	// Strategic opportunities decline an owner's retained orders; this reader
	// neither considers foreign orders nor writes observer/fog data.
	want = append(want, "engine/native_source_strategic_opportunity.go:strategicOpportunityAtCallback", "engine/native_governor_make_room.go:governorMoveCrowdedArmy") // Existing owner orders veto displacement; no route is disclosed.
	sort.Strings(want)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, pkg := range []string{"engine", "visibility"} {
		dir := filepath.Join("..", pkg)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				key := pkg + "/" + entry.Name() + ":" + fn.Name.Name
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if selector, ok := n.(*ast.SelectorExpr); ok && selector.Sel.Name == "MovementOrders" {
						seen[key] = true
					}
					return true
				})
				// The mixed working branch has a separately reviewed deny-only
				// empty-order early exit in this execution hook. Keep that WIP,
				// but do not admit arbitrary new readers or publish its mechanics.
				if key == "engine/retained_movement.go:cancelManualMovementOrders" && seen[key] {
					var body bytes.Buffer
					if err := printer.Fprint(&body, fset, fn.Body); err != nil {
						t.Fatal(err)
					}
					if fmt.Sprintf("%x", sha256.Sum256(body.Bytes())) != "3e39d4d0b7deb3672e9e96fddb97b11fab3ca326c54858c6187f4e818a530152" {
						t.Fatal("unreviewed working manual-order hook variant")
					}
					want = append(want, key)
				}
			}
		}
	}
	got := make([]string, 0, len(seen))
	for key := range seen {
		got = append(got, key)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("retained intent readers changed; re-audit observation dependency before keeping exclusion\nactual=%q\nreviewed=%q", got, want)
	}
}
