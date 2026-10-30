package ai

import (
	"testing"
)

// AI-062: actual Motivation::operator< AND chain has nontransitive
// incomparability, so list.sort cannot supply a portable native ordering.
func TestDiplomaticMotivationsStrictAscendingAndStableCallbackTies(t *testing.T) {
	type triple struct{ priority, kind, arg int }
	less := func(a, b triple) bool { return a.priority < b.priority && a.kind < b.kind && a.arg < b.arg }
	a, b, c := triple{1, 3, 3}, triple{2, 1, 5}, triple{3, 4, 4}
	if less(a, b) || less(b, a) || less(b, c) || less(c, b) || !less(a, c) {
		t.Fatal("source comparator counterexample wrong")
	}
	sorted, err := sortDiplomaticMotivations([]DiplomaticMotivation{{Kind: "friend", Priority: 1000}, {Kind: "gold", Priority: 900}, {Kind: "tie-first-callback", Priority: 900}})
	if err != nil {
		t.Fatal(err)
	}
	if sorted[0].Kind != "gold" || sorted[1].Kind != "tie-first-callback" || sorted[2].Kind != "friend" {
		t.Fatal("corrected source ascending/stable chronology", sorted)
	}
}
