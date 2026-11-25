package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// All source-authority root-envelope guards in their established order. Child
// codecs and semantic ValidateState checks remain independently mandatory.
var canonicalSourceJSONGuards = []struct {
	fields   []string
	validate func([]byte) error
}{
	{[]string{"native_diplomacy"}, validateNativeDiplomaticParticipantJSON},
	{[]string{"native_map_intelligence"}, validateNativeMapIntelligenceJSON},
	{[]string{"diplomatic_protocol"}, validateDiplomaticProtocolJSON},
	{[]string{"native_good_values"}, validateNativeWorldGoodsJSON},
	{[]string{"native_trade_routes", "units"}, validateNativeTradeStateJSON},
	{[]string{"units"}, validateNativeUnitMovementStateJSON},
	{[]string{"units"}, validateNativeUnitHealthStateJSON},
	{[]string{"units"}, validateNativeUnitVisionStateJSON},
	{[]string{"tiles"}, validateSourceCellEnvironmentJSON},
	{[]string{"pollution"}, validateNativeWorldStateJSON},
	{[]string{"native_source_turn"}, validateNativeSourceTurnJSON},
	{[]string{"units"}, validateNativeTransitStateJSON},
	{[]string{"native_physical_order", "native_observer_lifecycle", "native_lifecycle_journal", "native_army_roster"}, validateNativePhysicalOrderStateJSON},
}

// Scan the state root ONCE, then give each unchanged guard only its relevant
// envelopes. A large rules pin must not be reparsed by unrelated native
// guards. Preserve original field order, duplicate envelopes, decoded key casing
// and raw child bytes: a map/unmarshal/remarshal would lose last-field attacks.
func validateCanonicalSourceJSONForDecode(raw []byte) error {
	if err := validateCanonicalSourceJSON(raw); err == nil {
		return nil
	}
	// Failed or uncertain projection retains the exact original first-error
	// order, including malformed/nonobject/trailing JSON. If all guards pass,
	// the unchanged typed decoder still rejects invalid trailing/syntax input.
	for _, guard := range canonicalSourceJSONGuards {
		if err := guard.validate(raw); err != nil {
			return err
		}
	}
	return nil
}

func validateCanonicalSourceJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("source state requires object")
	}
	projections := make([][]byte, len(canonicalSourceJSONGuards))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		name := token.(string)
		lowerName := strings.ToLower(name)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		var encodedName []byte
		for index, guard := range canonicalSourceJSONGuards {
			for _, field := range guard.fields {
				// Existing physical/lifecycle guards use ToLower; others use
				// EqualFold. Select the union so neither Unicode rule is lost.
				if !strings.EqualFold(name, field) && lowerName != field {
					continue
				}
				if encodedName == nil {
					encodedName, err = json.Marshal(name)
					if err != nil {
						return err
					}
				}
				projection := projections[index]
				if len(projection) == 0 {
					projection = append(projection, '{')
				} else {
					projection = append(projection, ',')
				}
				projection = append(projection, encodedName...)
				projection = append(projection, ':')
				projections[index] = append(projection, value...)
				break
			}
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return fmt.Errorf("source state object not terminated")
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("source state has trailing JSON")
	}
	for index, guard := range canonicalSourceJSONGuards {
		projection := projections[index]
		if len(projection) == 0 {
			projection = []byte("{}")
		} else {
			projection = append(projection, '}')
		}
		if err := guard.validate(projection); err != nil {
			return err
		}
	}
	return nil
}
