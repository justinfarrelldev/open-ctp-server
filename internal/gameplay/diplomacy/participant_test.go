package diplomacy

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Foreigner::Initialize/LogRegardEvent/RecomputeRegard. Source cached500 does
// not change when an event is merely logged; individual signed decay truncates.
func TestParticipantCoreRetainsSourceCachedChronologyAndOwnedWeightedEvents(t *testing.T) {
	ctx := context.Background()
	core, err := NewParticipantCore([]string{"peer"})
	if err != nil {
		t.Fatal(err)
	}
	core, err = LogParticipantRegard(ctx, core, "peer", RegardDiplomacy, 1, -3, 0, "own")
	if err != nil {
		t.Fatal(err)
	}
	if core.Peers[0].Regard.Effective != 500 {
		t.Fatal("logging recomputed native cached total")
	}
	decay := [RegardCategoryCount]*RegardDecay{}
	for n := range decay {
		decay[n] = &RegardDecay{Positive: .5, Negative: .5}
	}
	next, err := RecomputeParticipantRegard(ctx, core, "peer", DiplomaticRegardRecompute{Round: 3, Decay: true, Base: 500, Decays: decay})
	if err != nil {
		t.Fatal(err)
	}
	if next.Peers[0].Regard.Effective != 499 || core.Peers[0].Regard.Effective != 500 || core.Peers[0].Influences.Buckets[0].Event.Delta != -3 {
		t.Fatal("individual decay or input ownership lost", next, core)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := LogParticipantRegard(cancelled, core, "peer", RegardDiplomacy, 1, -1, 0, "x"); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestParticipantConstructorCoreHasNoClockOrExecutionPermission(t *testing.T) {
	core, err := NewParticipantCore([]string{"peer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateParticipantConstructorCore(context.Background(), core); err != nil {
		t.Fatal(err)
	}
	if core.Peers[0].Regard.LastDecayRound != -1 || core.Peers[0].LastIncursion == nil || *core.Peers[0].LastIncursion != -1 {
		t.Fatal("constructor literal replaced by logical birth date", core)
	}
	changed := CloneParticipantCore(core)
	changed.Peers[0].Regard.Total = 0
	if err := ValidateParticipantConstructorCore(context.Background(), changed); err == nil {
		t.Fatal("constructor integrity guessed raw clock/mutation proof")
	}
	if core.Peers[0].Regard.Total != 500 {
		t.Fatal("owned constructor clone changed canonical data")
	}
}
func TestParticipantConstructorCodecClosedAndLegacyRegardRoundtrip(t *testing.T) {
	core, _ := NewParticipantCore([]string{"peer"})
	raw, err := json.Marshal(core)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ParticipantCore
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := ValidateParticipantConstructorCore(context.Background(), decoded); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(string(raw), `"phase":"constructor"`, `"phase":"constructor","phase":"constructor"`, 1), strings.Replace(string(raw), `"phase":`, `"Phase":`, 1), strings.Replace(string(raw), `"cache_generation":0,`, "", 1), strings.Replace(string(raw), `"regard":{`, `"regard":{"unknown":1,`, 1), strings.Replace(string(raw), `"trust":500`, `"trust":null`, 1)} {
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Fatal("accepted malformed constructor codec", bad)
		}
	}
}
