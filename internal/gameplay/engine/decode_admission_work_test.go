package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Independent one-admission reference: strict raw envelopes -> fresh typed
// state -> guarded semantic clone. No callbacks or borrowed roots intervene.
func oneAdmissionDecodeReference(raw []byte) (State, error) {
	// Exact raw guards from this committed decoder, not newer native schemas.
	for _, validate := range []func([]byte) error{validateDiplomaticProtocolJSON, validateNativeWorldGoodsJSON, validateNativeTradeStateJSON, validateNativeUnitMovementStateJSON, validateNativeUnitHealthStateJSON, validateSourceCellEnvironmentJSON, validateNativeWorldStateJSON, validateNativeSourceTurnJSON, validateNativeTransitStateJSON, validateNativePhysicalOrderStateJSON} {
		if err := validate(raw); err != nil {
			return State{}, err
		}
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, err
	}
	return canonicalClone(state)
}
func TestCanonicalDecodeDoesNotRepeatStateAdmissionBeforeGuardedClone(t *testing.T) {
	state := runtimeStartedState(t)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := oneAdmissionDecodeReference(raw)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := decodeCanonicalStateJSON(raw)
	if err != nil || !reflect.DeepEqual(actual, reference) {
		t.Fatal("admission semantics differ", err)
	}
	baseline := testing.AllocsPerRun(5, func() {
		if _, err := oneAdmissionDecodeReference(raw); err != nil {
			t.Fatal(err)
		}
	})
	got := testing.AllocsPerRun(5, func() {
		if _, err := decodeCanonicalStateJSON(raw); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("decode allocations %.0f; one guarded admission %.0f", got, baseline)
	if got > baseline+1 {
		t.Fatalf("duplicate state admission remains: actual %.0f allocations vs one guarded admission %.0f", got, baseline)
	}
}
