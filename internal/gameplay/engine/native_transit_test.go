package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeTransitFixture(t *testing.T) State {
	t.Helper()
	s := nativeArmyRosterFixture(t, func(rt *rules.RuntimeRules) { rt.NativeTransitVersion = rules.NativeTransitVersion })
	appendPhysicalUnit(t, &s, "actual", "player-a", "t0", 0)
	return s
}

// UnitData construction starts clear; SetPosition sets IN_WORMHOLE ONLY after
// g_wormhole.CheckEnter. Orbital IN_SPACE is a different source bit.
func TestNativeTransitActualBirthFalseAndOldNilUnknown(t *testing.T) {
	s := nativeTransitFixture(t)
	u, _ := unitByID(s, "actual")
	if u.NativeTransit == nil || u.NativeTransit.Version != rules.NativeTransitVersion || u.NativeTransit.InWormhole {
		t.Fatal("actual fresh source flag unavailable", u.NativeTransit)
	}
	value, err := SourceUnitInWormhole(s, "actual")
	if err != nil || value {
		t.Fatal(value, err)
	}
	old := nativeLifecycleJournalFixture(t)
	if _, err := SourceUnitInWormhole(old, "z"); err == nil {
		t.Fatal("old nil flag became false")
	}
	copy, err := canonicalClone(s)
	if err != nil {
		t.Fatal(err)
	}
	copy.Units[0].NativeTransit.InWormhole = true
	if u.NativeTransit.InWormhole {
		t.Fatal("flag aliases execution clone")
	}
	before := *u
	u.InSpace = true
	u.TileID = ""
	u.ReentryTileID = "t0"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	if u.NativeTransit.InWormhole || u.ArmyID == "" {
		t.Fatal("orbital transfer became wormhole/removed real army")
	}
}
func TestNativeTransitClosedVersionedOptionalCanonicalWire(t *testing.T) {
	s := nativeTransitFixture(t)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{`"native_transit":null,"native_transit":`, `"Native_Transit":null,"native_transit":`} {
		bad := bytes.Replace(raw, []byte(`"native_transit":`), []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("ambiguous/null flag accepted", replacement)
		}
	}
	for _, replacement := range []string{`"in_wormhole":null`, `"in_wormhole":false,"in_wormhole":true`, `"In_Wormhole":true`, `"unknown":true`, `"in_wormhole":1`} {
		bad := bytes.Replace(raw, []byte(`"in_wormhole":false`), []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("malformed true/unknown field accepted", replacement)
		}
	}
	var flag NativeUnitTransit
	if json.Unmarshal([]byte(`{"version":"future","in_wormhole":true}`), &flag) == nil {
		t.Fatal("future flag version admitted")
	}
}
func TestNativeTransitUnsupportedActualWormholeBodyFailsWithoutEffects(t *testing.T) {
	s := nativeTransitFixture(t)
	s.Units[0].NativeTransit.InWormhole = true
	before, _ := CanonicalStateJSON(s)
	cmd := fixtureCommand()
	cmd.Type = CommandSleep
	cmd.Payload = []byte(`{"unit_id":"actual"}`)
	if _, events, _, err := Apply(s, cmd, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("unsupported actual portal branch silently executed")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("unavailable portal body changed canonical state/RNG/IDs")
	}
}
