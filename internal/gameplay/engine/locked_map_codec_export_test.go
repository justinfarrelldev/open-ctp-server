package engine

import "testing"

// Inject the non-wire-fixed shape at the actual Map dispatch, after planning's
// canonical clone. An empty omitempty slice at the PG97 root wouldn't survive
// that earlier clone and would exercise only the positive chooser path.
func PG97MapCodecSources(t *testing.T, chooser LockedNativeIntentChooser, sources Sources) (State, string, Sources) {
	t.Helper()
	root := capturedBatchState(t)
	if root.Revision != 97 {
		t.Fatal("expected PG97 opener")
	}
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	route := newLockedNativeIntentRoute(root, actor, chooser, nil)
	route.mapIntent = func(s State, h LockedNativeDecisionInput) (NativeParticipantMapAnalysis, bool, error) {
		s.AchievedFeatIDs = []string{}
		return sources.mapIntent(s, h)
	}
	sources.lockedNativeIntent = route
	return root, actor, sources
}
