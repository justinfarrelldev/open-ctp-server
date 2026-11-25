package engine

import "testing"

func TestGovernorWartimeSwitchPreservesQueuedTail(t *testing.T) {
	c := City{ID: "c", Queue: []ProductionItem{{EntryID: "prior"}, {EntryID: "later"}}}
	payload := nativeGovernorChangeCurrent(c, "defender")
	if payload.Operation != "change-current" || payload.QueueVersion == "" || len(payload.Entries) != 2 || payload.Entries[0].ItemID != "defender" || payload.Entries[1].EntryID != "later" {
		t.Fatalf("wrong replacement: %+v", payload)
	}
}
