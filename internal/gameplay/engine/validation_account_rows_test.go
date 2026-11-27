package engine

import (
	"math"
	"reflect"
	"testing"
)

// A turn-local slot read owns its accounts. One city's production or one
// country's treasury must not cause every other private account to be copied.
func TestSlotRefreshOwnsOnlyChangedAccountImages(t *testing.T) {
	s, err := copyOwnedStateFields(establishedSlotState(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var c schedulerSlotCertificates
	refresh := func() {
		t.Helper()
		old := c.world
		c.refresh(slotValidationInputs(s), r)
		if c.world == nil || c.world == old {
			t.Fatal("refresh declined")
		}
	}
	refresh()
	before := c.world
	if len(s.Cities) < 2 || len(s.Nations) < 2 || before.Nations[1].NativeParticipant == nil || before.Cities[1].NativeEconomy == nil {
		t.Fatal("missing captured account histories")
	}
	s.Nations[0].Gold++
	s.Cities[0].StoredProduction++
	refresh()
	if c.world.Nations[1].NativeParticipant != before.Nations[1].NativeParticipant || c.world.Cities[1].NativeEconomy != before.Cities[1].NativeEconomy {
		t.Fatal("refresh recopied an unchanged country's or city's private history")
	}
	if c.world.Nations[1].NativeParticipant == s.Nations[1].NativeParticipant || c.world.Cities[1].NativeEconomy == s.Cities[1].NativeEconomy || &c.world.Nations[0] == &s.Nations[0] || &c.world.Cities[0] == &before.Cities[0] {
		t.Fatal("renewal borrowed a live account or rewrote the predecessor")
	}
	if before.Nations[0].Gold+1 != c.world.Nations[0].Gold || before.Cities[0].StoredProduction+1 != c.world.Cities[0].StoredProduction {
		t.Fatal("lost a changed record")
	}
	var cold schedulerSlotCertificates
	cold.refresh(slotValidationInputs(s), r)
	if cold.world == nil || !reflect.DeepEqual(cold.world, c.world) || cold.missing != c.missing {
		t.Fatal("sparse account freeze != full freeze")
	}
	// After one more valid change, a later invalid account must not
	// replace even part of the previous image or mask.
	old, missing := c.world, c.missing
	s.Nations[1].NativeParticipant.Invocation++
	s.Cities[len(s.Cities)-1].NativeEconomy.Happiness = math.NaN()
	c.refresh(slotValidationInputs(s), r)
	if c.world != old || c.missing != missing || old.Nations[1].NativeParticipant.Invocation == s.Nations[1].NativeParticipant.Invocation || math.IsNaN(old.Cities[len(s.Cities)-1].NativeEconomy.Happiness) {
		t.Fatal("late invalid account changed private validator inputs")
	}
}
