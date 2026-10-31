package engine

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeMemberOrderState(t *testing.T, native bool) State {
	t.Helper()
	if native {
		s := nativePhysicalOrderFixture(t)
		var err error
		s, err = InitializeAIOrdinaryBodyHistory(s)
		if err != nil {
			t.Fatal(err)
		}
		s, err = InitializeAIEvidenceVerification(s)
		if err != nil {
			t.Fatal(err)
		}
		s, err = InitializeAIPhysicalBodyHistory(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := InitializeNativePhysicalOrder(&s); err != nil {
			t.Fatal(err)
		}
		appendPhysicalUnit(t, &s, "Z", "player-a", "t0", 0)
		appendPhysicalUnit(t, &s, "A", "player-a", "t0", 0)
		return s
	}
	s := sharedNativePartyState(t, 1000, 100)
	unit := s.Units[0]
	s.Units[0].ID = "Z"
	unit.ID = "A"
	s.Units = append(s.Units, unit)
	return s
}
func TestNativeArmyActualMemberOrderAndLegacyLexicalOmissionAcrossCanonicalRestart(t *testing.T) {
	for _, native := range []bool{false, true} {
		s := nativeMemberOrderState(t, native)
		command := fixtureCommand()
		command.Type = CommandArmyCreate
		command.Payload = []byte(`{"army_id":"ordered","unit_ids":["Z","A"]}`)
		next, _, _, err := Apply(s, command, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		raw, err := CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		expected := []string{"A", "Z"}
		if native {
			expected = []string{"Z", "A"}
			if restored.Armies[0].MemberOrderVersion != rules.OriginalArmyMemberOrderVersion {
				t.Fatal("actual new source-order version missing")
			}
		} else if bytes.Contains(raw, []byte("member_order_version")) {
			t.Fatal("legacy group silently acquired source order")
		}
		if !reflect.DeepEqual(restored.Armies[0].UnitIDs, expected) {
			t.Fatal("actual group order changed by canonical restart", restored.Armies[0])
		}
	}
}
func TestNativeArmyMemberOrderClosedVersionAndNoOldGroupMigration(t *testing.T) {
	s := nativeMemberOrderState(t, false)
	s.Armies = []Army{{ID: "old", OwnerID: "player-a", UnitIDs: []string{"Z", "A"}}}
	for i := range s.Units {
		s.Units[i].ArmyID = "old"
	}
	raw, _ := CanonicalStateJSON(s)
	for _, metadata := range []string{`"member_order_version":null,`, `"member_order_version":"future",`, `"member_order_version":"ctp2-2003-army-member-order-v1","member_order_version":"ctp2-2003-army-member-order-v1",`} {
		bad := bytes.Replace(raw, []byte(`"id":"old"`), []byte(metadata+`"id":"old"`), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid/duplicate native member order profile admitted")
		}
	}
}

func TestNativeArmyBodyEvidenceKeepsActualSemanticMemberOrder(t *testing.T) {
	s := nativeMemberOrderState(t, true)
	for i := range s.Players {
		if s.Players[i].ID == "player-a" {
			s.Players[i].Controller = ControllerAI
		}
	}
	command := fixtureCommand()
	command.Type = CommandArmyCreate
	command.Payload = []byte(`{"army_id":"ordered","unit_ids":["Z","A"]}`)
	next, events, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.PhysicalOrderVersion != rules.NativePhysicalOrderVersion || len(fact.OwnArmiesAfter) != 1 || !reflect.DeepEqual(fact.OwnArmiesAfter[0].UnitIDs, []string{"Z", "A"}) {
		t.Fatal("native journal lost actual member sequence", fact)
	}
	if err := ValidateAIPhysicalBodyObservation(fact, "player-a", next.Phase.Turn); err != nil {
		t.Fatal(err)
	}
}
