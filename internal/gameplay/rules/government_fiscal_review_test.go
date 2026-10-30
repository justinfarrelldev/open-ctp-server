package rules

import "testing"

func TestGovernmentFiscalExactPercentUsesRoundTripFractionNotLossyMultiplyTruncation(t *testing.T) {
	for percent := 0; percent <= 100; percent++ {
		raw := float64(percent) / 100
		profile := &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: raw}
		got, known := profile.ExactSciencePercent()
		if !known || got != percent {
			t.Fatal("exact integer command fraction rejected because binary multiply rounded down", percent, raw, got, known)
		}
	}
	fractional := &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: 0.333}
	if _, known := fractional.ExactSciencePercent(); known {
		t.Fatal("fractional percent rounded into native integer certainty")
	}
}
