package engine

import "testing"

func TestGoalWriterJoinKeepsMismatchedMiddleRow(t *testing.T) {
	r := NativeSourceCallbackReference{Actor: "actor"}
	w := &NativeSourceSchedulerWork{LastGoalChanges: &r}
	e := &NativeSourceGoalEvaluation{Callback: r, Explore: &NativeSourceExploreDecision{}}
	g := NativeSourceGoal{Evaluation: e}
	var j goalWriterJoin
	j.observe(g, w, "actor")
	if !j.matches(w) {
		t.Fatal("valid row lost writer")
	}
	e.Callback.SubjectID = "different"
	j.observe(g, w, "actor")
	e.Callback = r
	j.observe(g, w, "actor")
	if j.matches(w) {
		t.Fatal("later row hid a mismatch")
	}
}
