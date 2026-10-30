package engine

import "testing"

// AI-067 Player2040: do not accumulate candidate requirements or stop at-1.
func TestNativePipelineAutomaticWagesUsesIndependentCandidateAndLegalMinimum(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, tc := range []struct{ gold, want int }{{10, 1}, {5, -2}, {3, -2}} {
			state, runtime := nativePipelineState(t)
			state.Players[0].Controller = controller
			level := 2
			state.Nations[0].Wages = &level
			state.Nations[0].Gold = tc.gold
			if err := normalizeNativePipelineWages(&state, runtime); err != nil {
				t.Fatal(err)
			}
			if *state.Nations[0].Wages != tc.want || state.Nations[0].Gold != tc.gold {
				t.Fatalf("no second debit; actualwallet%d=>level%d, got%+v", tc.gold, tc.want, state.Nations[0])
			}
		}
	}
}
