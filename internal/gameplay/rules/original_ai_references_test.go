package rules

import (
	"reflect"
	"testing"
)

func originalAIGameReferenceFixture() map[string][]byte {
	return map[string][]byte{"Units.txt": []byte("UNIT_ROOT { Cargo { Size 3 } }"), "buildings.txt": []byte("IMPROVE_ROOT {}"), "Wonder.txt": []byte("WONDER_ROOT {}"), "Advance.txt": []byte("ADVANCE_ROOT {}"), "tileimp.txt": []byte("TILEIMP_ROOT {}"), "govern.txt": []byte("GOVERNMENT_ROOT {}"), "Orders.txt": []byte("ORDER_MOVE { EventName \"\" } ORDER_ATTACK {}")}
}

// Purpose: resolve original AI foreign record names against caller-selected game
// catalogs, without running the legacy partial AI importer or deriving any world
// state. Game rule values are deliberately outside this names-only adapter.
func TestOriginalAIReferenceCatalogsPreserveRecordNames(t *testing.T) {
	refs, err := CompileOriginalAIReferences(originalAIGameReferenceFixture())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ref := range refs {
		if ref.Kind == "Order" {
			got = ref.IDs
		}
	}
	if !reflect.DeepEqual(got, []string{"ORDER_MOVE", "ORDER_ATTACK"}) {
		t.Fatalf("order table indices=%v", got)
	}
	catalog := mustOriginalAI(t, OriginalAIInput{Files: originalAIInputFixture().Files, References: refs})
	if _, _, err := CanonicalOriginalAI(catalog); err != nil {
		t.Fatal(err)
	}
}

// Purpose: names-only import may ignore field semantics, but never truncated
// record framing, duplicate indexes, or a wrong catalog. No silent fallback.
func TestOriginalAIReferenceCatalogFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(map[string][]byte)
	}{
		{"missing", func(f map[string][]byte) { delete(f, "Orders.txt") }},
		{"duplicate", func(f map[string][]byte) { f["Orders.txt"] = []byte("ORDER_MOVE {} order_move {}") }},
		{"truncated", func(f map[string][]byte) { f["Units.txt"] = []byte("UNIT_ROOT { Cargo { }") }},
		{"wrong-kind", func(f map[string][]byte) { f["Orders.txt"] = []byte("UNIT_NOT_ORDER {}") }},
		{"garbage", func(f map[string][]byte) { f["Orders.txt"] = []byte("ORDER_MOVE {} junk") }},
		{"empty", func(f map[string][]byte) { f["Orders.txt"] = nil }},
		{"extra-file", func(f map[string][]byte) { f["unknown.txt"] = []byte("X {}") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := originalAIGameReferenceFixture()
			tc.mutate(files)
			if _, err := CompileOriginalAIReferences(files); err == nil {
				t.Fatal("invalid game reference table accepted")
			}
		})
	}
}
