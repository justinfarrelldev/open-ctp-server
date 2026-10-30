package retail

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func researchOfferFixture() ResearchOfferInput {
	return ResearchOfferInput{MinChoices: 3, JustGot: -1, Advances: []ResearchOfferAdvance{{ID: "Z", AgeAllowed: true, ModAllowed: true}, {ID: "A", AgeAllowed: true, ModAllowed: true}, {ID: "F", AgeAllowed: true, ModAllowed: true}, {ID: "H", AgeAllowed: true, ModAllowed: true}, {ID: "C", AgeAllowed: true, ModAllowed: true}, {ID: "D", AgeAllowed: true, ModAllowed: true}}, Ages: []uint16{0, 0, 0, 0, 0, 0}}
}
func TestResearchOffersSourceOrdinalPruningRNGAndSafeStableRemoval(t *testing.T) {
	in := researchOfferFixture()
	var bounds []int
	result, err := ResetResearchOffers(context.Background(), in, func(n int) (int, error) { bounds = append(bounds, n); return 1, nil })
	if err != nil || !reflect.DeepEqual(bounds, []int{6, 5, 4}) || !reflect.DeepEqual(result.Offered, []bool{true, false, false, false, true, true}) || !reflect.DeepEqual(result.Ages, []uint16{0, 1, 1, 1, 0, 0}) || result.JustEnabled != 0 {
		t.Fatalf("native sorted DB slots/RNG/excluded byte memmove: %+v/%v/%v", result, bounds, err)
	}
	if !reflect.DeepEqual(in.Ages, []uint16{0, 0, 0, 0, 0, 0}) {
		t.Fatal("modified retained age input")
	}
	result.Ages[0] = 999
	if in.Ages[0] != 0 {
		t.Fatal("returned age aliases input")
	}
}
func TestResearchOffersNewlyEnabledPriorityAgeChronologyAndNoDrawBranches(t *testing.T) {
	in := researchOfferFixture()
	in.MinChoices = 2
	in.Advances[0].Owned = true
	in.JustGot = 0
	in.Advances[1].Prerequisites = []int{0}
	in.Advances[2].Prerequisites = []int{0}
	in.Advances[3].Prerequisites = []int{3}
	in.Advances[4].AgeAllowed = false
	in.Ages = []uint16{50, 0, 9, 2, 3, 20}
	result, err := ResetResearchOffers(context.Background(), in, func(int) (int, error) { t.Fatal("exact newest-enabled cutoff drew RNG"); return 0, nil })
	if err != nil || result.JustEnabled != 2 || !reflect.DeepEqual(result.Offered, []bool{false, true, true, false, false, false}) || !reflect.DeepEqual(result.Ages, []uint16{50, 0, 0, 2, 3, 22}) {
		t.Fatal("source newest-prerequisite/low-cutoff double-aging/self-loop exclusion", result, err)
	}
	in.MinChoices = 9
	in.Advances[5].ModAllowed = false
	result, err = ResetResearchOffers(context.Background(), in, func(int) (int, error) { t.Fatal("below min choices drew RNG"); return 0, nil })
	if err != nil || !reflect.DeepEqual(result.Offered, []bool{false, true, true, false, false, false}) || result.Ages[5] != 20 {
		t.Fatal("known mod rejection/below-min branch", result, err)
	}
}
func TestResearchOffersValidationBeforeRNGAndFailureIsolation(t *testing.T) {
	for _, kind := range []string{"negative-min", "over-min", "missing-age", "bad-age", "duplicate-id", "bad-prereq", "bad-justgot", "nil-rng"} {
		t.Run(kind, func(t *testing.T) {
			in := researchOfferFixture()
			draw := func(int) (int, error) { t.Fatal("invalid frame consumed RNG"); return 0, nil }
			switch kind {
			case "negative-min":
				in.MinChoices = -1
			case "over-min":
				in.MinChoices = MaxResearchOfferAdvances + 1
			case "missing-age":
				in.Ages = nil
			case "bad-age":
				in.Ages[0] = 1001
			case "duplicate-id":
				in.Advances[1].ID = "Z"
			case "bad-prereq":
				in.Advances[0].Prerequisites = []int{99}
			case "bad-justgot":
				in.JustGot = 0
			case "nil-rng":
				draw = nil
			}
			if _, err := ResetResearchOffers(context.Background(), in, draw); err == nil {
				t.Fatal("invalid source offering input admitted")
			}
		})
	}
	for _, draw := range []func(int) (int, error){func(n int) (int, error) { return n, nil }, func(int) (int, error) { return -1, nil }, func(int) (int, error) { return 0, errors.New("draw failed") }} {
		in := researchOfferFixture()
		out, err := ResetResearchOffers(context.Background(), in, draw)
		if err == nil || len(out.Offered) != 0 || len(out.Ages) != 0 {
			t.Fatal("failed RNG yielded publishable partial offering", out, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ResetResearchOffers(ctx, researchOfferFixture(), nil); err != context.Canceled {
		t.Fatal("canceled offering accepted", err)
	}
}
