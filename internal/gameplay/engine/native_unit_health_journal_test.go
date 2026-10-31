package engine

import "testing"

func TestNativeUnitHealthPhysicalJournalOwnsExactCurrentAndLegacyOmission(t *testing.T) {
 unit:=Unit{ID:"unit",TypeID:"UNIT_WARRIOR",Health:1,MaxHealth:10,NativeHealth:&NativeUnitHealth{Version:NativeUnitHealthVersion,Current:.5}}
 fact:=physicalUnitFact(unit)
 if fact.NativeHealth==nil||fact.NativeHealth.Current!=.5 {t.Fatal("physical body lost exact HP",fact)}
 copy:=cloneAIPhysicalUnits([]AIPhysicalUnitFact{fact})
 copy[0].NativeHealth.Current=9
 if fact.NativeHealth.Current!=.5||unit.NativeHealth.Current!=.5 {t.Fatal("journal HP aliases source/copy")}
 unit.NativeHealth=nil
 if physicalUnitFact(unit).NativeHealth!=nil {t.Fatal("old fact acquired invented HP")}
}
