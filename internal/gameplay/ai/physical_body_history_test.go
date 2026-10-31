package ai

import (
	"encoding/json"
	"testing"
)

func TestPhysicalBodyHistoryPageWireUsesClosedBodiesField(t *testing.T) {
	raw, err := json.Marshal(PhysicalBodyHistoryPage{Schema: PhysicalBodyHistoryPageVersion, Bodies: []PhysicalBodyHistoryEntry{}})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["bodies"]) != "[]" {
		t.Fatal("physical history page wire lost correctly named typed body entries", string(raw))
	}
	if _, bad := fields["physical-bodys"]; bad {
		t.Fatal("misspelled alternate body concept escaped")
	}
}
