package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestNativeTransitProjectionOwnerOnlyFalseKnownAndForeignBitNoninterference(t *testing.T) {
	s := nativeLifecycleServiceFixture(t, func(rt *rules.RuntimeRules) { rt.NativeTransitVersion = rules.NativeTransitVersion })
	s.Units = append(s.Units, engine.Unit{ID: "other-observer", OwnerID: "account-8", TileID: "next", Domain: engine.DomainLand, Movement: 1, MaxMovement: 1, Health: 1, MaxHealth: 1, VisibilityRange: 2})
	if err := engine.NativePhysicalUnitAppended(&s, "other-observer"); err != nil {
		t.Fatal(err)
	}
	own, err := visibility.Project(s, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range own.Units {
		if u.OwnerID == "account-7" {
			if u.NativeTransit == nil || u.NativeTransit.InWormhole {
				t.Fatal("owned genuine false is unknown/true")
			}
			found = true
		}
	}
	if !found || own.Rules.NativeTransitVersion != rules.NativeTransitVersion {
		t.Fatal("source transit owner/profile missing")
	}
	foreign, err := visibility.Project(s, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range foreign.Units {
		if u.OwnerID != "account-8" && u.NativeTransit != nil {
			t.Fatal("foreign private source bit exposed")
		}
	}
	before, _ := json.Marshal(foreign)
	for i := range s.Units {
		if s.Units[i].OwnerID == "account-7" {
			s.Units[i].NativeTransit.InWormhole = true
		}
	}
	changed, err := visibility.Project(s, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(changed)
	if !bytes.Equal(before, after) {
		t.Fatal("foreign private transit bit changed owner observation")
	}
	// Returned owner metadata is never a mutable canonical pointer.
	for _, u := range own.Units {
		if u.OwnerID == "account-7" {
			u.NativeTransit.InWormhole = false
		}
	}
	if !s.Units[0].NativeTransit.InWormhole {
		t.Fatal("owned DTO aliases canonical transit marker")
	}
}
