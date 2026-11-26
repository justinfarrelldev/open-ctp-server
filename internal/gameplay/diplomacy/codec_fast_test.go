package diplomacy

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestPlainParticipantShapeRejectsNonStructuralEncoding(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[struct {
			Optional string `json:"s,omitempty"`
		}](),
		reflect.TypeFor[struct{ DiplomaticDecision }](),
		reflect.TypeFor[[]byte](), reflect.TypeFor[json.RawMessage](), reflect.TypeFor[map[string]int](),
	} {
		if plainParticipantShape(typ, map[reflect.Type]bool{}) {
			t.Fatal("unsafe canonical shape", typ)
		}
	}
}

func TestParticipantCoreCanonicalReadAndShapeFallback(t *testing.T) {
	c, err := NewParticipantCore([]string{"one", "two", "three", "four", "five", "six", "seven"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var got ParticipantCore
	n := testing.AllocsPerRun(5, func() {
		if e := json.Unmarshal(raw, &got); e != nil {
			t.Fatal(e)
		}
	})
	if !reflect.DeepEqual(got, c) {
		t.Fatal("changed canonical participant")
	}
	t.Logf("canonical seven-peer participant %.0f allocations", n)
	if n > 300 {
		t.Errorf("canonical participant allocated %.0f times", n)
	}
	type plain ParticipantCore
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	for _, input := range [][]byte{pretty.Bytes(), bytes.Replace(raw, []byte(`"contact":false`), []byte(`"contact":null`), 1), bytes.Replace(raw, []byte(`"contact":false`), []byte(`"contact":true,"contact":false`), 1), bytes.Replace(raw, []byte(`"contact":false,`), nil, 1), bytes.Replace(raw, []byte(`"policy_id"`), []byte(`"Policy_ID"`), 1), bytes.Replace(raw, []byte(`"Public":[500`), []byte(`"Public":[0,500`), 1)} {
		var want plain
		refErr := participantJSONShape(input, reflect.TypeFor[plain]())
		if refErr == nil {
			refErr = json.Unmarshal(input, &want)
		}
		got = ParticipantCore{}
		e := json.Unmarshal(input, &got)
		if (e == nil) != (refErr == nil) || e != nil && e.Error() != refErr.Error() || e == nil && !reflect.DeepEqual(ParticipantCore(want), got) {
			t.Fatalf("got %v expected %v", e, refErr)
		}
	}
}
