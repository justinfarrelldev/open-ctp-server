package rules

import (
	"encoding/json"
	"fmt"
)

const OriginalFoundingHistoryVersion = "ctp2-2003-owned-founding-history-v1"

// FoundingHistoryProfile is explicitly enabled only in a fresh immutable pin.
// Absence preserves old city-event bytes; null/unknown never mean legacy.
type FoundingHistoryProfile string

func (v *FoundingHistoryProfile) UnmarshalJSON(raw []byte) error {
	var version *string
	if err := json.Unmarshal(raw, &version); err != nil {
		return err
	}
	if version == nil || *version != "" && *version != OriginalFoundingHistoryVersion {
		return fmt.Errorf("unsupported founding history profile")
	}
	*v = FoundingHistoryProfile(*version)
	return nil
}
