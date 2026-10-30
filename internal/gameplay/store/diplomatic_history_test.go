package store

import (
	"strings"
	"testing"
)

func TestDiplomaticHistorySQLFiltersBeforeRenumberingAndUsesOwnClosedFamily(t *testing.T) {
	if !strings.Contains(selectAIDiplomaticWindowQuery, "->'diplomacy'") || !strings.Contains(selectAIDiplomaticWindowQuery, "->>'diplomacy_schema'") || strings.Contains(selectAIDiplomaticWindowQuery, "->'cities'") {
		t.Fatal("wrong diplomacy family")
	}
	if !strings.Contains(selectAIDiplomaticWindowQuery, "city.fact->>'player_id' = $2") || !strings.Contains(selectAIDiplomaticWindowQuery, "city.fact - 'ordinal'") {
		t.Fatal("owner boundary missing")
	}
}
