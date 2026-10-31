package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const OriginalArmyMemberOrderVersion = "ctp2-2003-army-member-order-v1"

type ArmyMemberOrderProfile string

func (p *ArmyMemberOrderProfile) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("null army member-order profile")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	if value != "" && value != OriginalArmyMemberOrderVersion {
		return fmt.Errorf("unsupported army member-order profile")
	}
	*p = ArmyMemberOrderProfile(value)
	return nil
}
