package engine

// Reduce the ordered rows to the two outstanding obligations while they are
// already resident. Every matching row names the identical complete callback:
// validating LastGoalChanges against the live slot therefore binds them all.
type goalWriterJoin struct{ mismatch, needsCityChronology bool }

func (j *goalWriterJoin) observe(g NativeSourceGoal, w *NativeSourceSchedulerWork, actor string) {
	if w == nil || j.mismatch {
		return
	}
	e := g.Evaluation
	j.mismatch = actor == "" || w.LastGoalChanges == nil || e.Callback != *w.LastGoalChanges || (e.Settlement == nil && e.City == nil && e.Explore == nil && e.Hut == nil && !nativeSourceUnrankedGoal(g))
	j.needsCityChronology = j.needsCityChronology || e.Unavailable == "unjoined-city-map"
}
func (j goalWriterJoin) matches(w *NativeSourceSchedulerWork) bool {
	return !j.mismatch && (!j.needsCityChronology || nativeSourceCityEvaluationPrecedesCurrentAgents(*w.LastGoalChanges, w))
}
