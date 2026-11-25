package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Explicit selection separates real source Player bits from older numerical
// relation/embassy components. Complete native lifecycle requires this profile.
const NativePlayerContactsVersion = "ctp2-source-player-contacts-v1"

func validateNativePlayerContacts(r RuntimeRules) error {
	if r.NativePlayerContactsVersion == "" {
		return nil
	}
	if r.NativePlayerContactsVersion != NativePlayerContactsVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativeController == nil || r.NativeController.Version != NativeParticipantLifecycleVersion {
		return fmt.Errorf("native player contacts require source participant lifecycle")
	}
	return nil
}
func validateNativePlayerContactsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("native player contacts require object")
	}
	seen, records := false, false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		records = records || key == "records"
		if !strings.EqualFold(key, "native_player_contacts_version") {
			continue
		}
		var version string
		if seen || key != "native_player_contacts_version" || json.Unmarshal(value, &version) != nil || version != NativePlayerContactsVersion {
			return fmt.Errorf("ambiguous/unsupported native player contacts")
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("native player contacts require runtime definitions")
	}
	return nil
}
