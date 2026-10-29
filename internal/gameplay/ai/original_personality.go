package ai

import (
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The admitted record has already been schema-validated and independently owned.
// Keep one source-bit reader for strategic and diplomatic trait projections.
func originalPersonalityPredicate(record rules.RetailRawRecord) func(string, string) bool {
	return func(group, flag string) bool {
		for _, field := range record.Fields {
			if !strings.EqualFold(field.Key, group) {
				continue
			}
			for _, value := range field.Values {
				if strings.EqualFold(value, flag) {
					return true
				}
			}
		}
		return false
	}
}
