package engine

import (
	"bytes"
	"encoding/json"
	"testing"
	"unsafe"
)

// Observe storage only in this test. Game code compares values and cannot
// assume a goal passed through the decoder.
func TestExploreDecodedRowsShareOnlyKnownLiterals(t *testing.T) {
	goal := NativeSourceGoal{TypeID: "GOAL_EXPLORE", Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Version: nativeExploreDecisionVersion}}}
	raw, err := json.Marshal(goal)
	if err != nil {
		t.Fatal(err)
	}
	var a, b NativeSourceGoal
	for _, dst := range []*NativeSourceGoal{&a, &b} {
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	if unsafe.StringData(a.TypeID) != unsafe.StringData(b.TypeID) || unsafe.StringData(a.Evaluation.Explore.Version) != unsafe.StringData(b.Evaluation.Explore.Version) {
		t.Fatal("repeated Explore literals retain independent backing arrays")
	}
	foreign := bytes.ReplaceAll(raw, []byte(`"GOAL_EXPLORE"`), []byte(`"goal_explore"`))
	foreign = bytes.ReplaceAll(foreign, []byte(nativeExploreDecisionVersion), []byte("foreign-version"))
	if err := json.Unmarshal(foreign, &b); err != nil || b.TypeID != "goal_explore" || b.Evaluation.Explore.Version != "foreign-version" {
		t.Fatal("changed foreign literals", err)
	}
}
