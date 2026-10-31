package ai

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Keep the existing policy API over the single source-bit reader shared with
// actual ordinary participant construction. This is not an authority seal.
func originalPersonalityPredicate(record rules.RetailRawRecord) func(string, string) bool {
	return rules.OriginalPersonalityPredicate(record)
}
