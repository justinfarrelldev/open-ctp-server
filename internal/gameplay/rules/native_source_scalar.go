package rules

import "fmt"

// Native generated defaults require actual ABSENCE, not a valueless/truncated
// declaration. RetailRawRecord.Values intentionally returns only each field's
// first token; these scalar source profiles require its entire closed shape.
func nativeSourceScalar(record RetailRawRecord, name string) (string, bool, error) {
	value := ""
	declared := false
	for _, field := range record.Fields {
		if field.Key != name {
			continue
		}
		if declared || len(field.Values) != 1 || len(field.Fields) != 0 {
			return "", false, fmt.Errorf("duplicate/malformed raw scalar %s.%s", record.ID, name)
		}
		declared = true
		value = field.Values[0]
	}
	return value, declared, nil
}
