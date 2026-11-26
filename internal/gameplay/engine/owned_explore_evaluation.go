package engine

import (
	"math"
	"slices"
	"unicode/utf8"
)

// For the pure exploration variant all mutable storage is in the Explore
// record and its overlay slice. Numeric values round-trip exactly when finite.
// The fixed fields, including the longest JSON number spelling, consume less
// than 2 KiB (checked by TestExploreEvaluationFixedWireBudget). The remaining
// 6 KiB pays for variable text at the worst-case escape rate and for overlay
// punctuation. On any uncertainty use the normalizing, exact-size copier.
func copySimpleExploreEvaluation(e *NativeSourceGoalEvaluation) *NativeSourceGoalEvaluation {
	p := e.Explore
	if p == nil || e.CityDecision != nil || e.SettlementDecision != nil || e.Hut != nil || e.City != nil || e.PriorityBounds != nil || e.Settlement != nil || e.RawPriority != nil || e.Needed != nil {
		return nil
	}
	f := p.NeededWitness
	for _, v := range [...]float64{f.Attack, f.Defense, f.Ranged, f.Value, f.LandBombard, f.WaterBombard, f.AirBombard} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
	}
	budget := 6 << 10
	text := func(s string) bool {
		if len(s) > budget/6 || !utf8.ValidString(s) {
			return false
		}
		budget -= 6 * len(s)
		return true
	}
	ref := func(r *NativeSourceCallbackReference) bool {
		return text(r.SubjectID) && text(r.Version) && text(r.RulesHash) && text(r.ProgramHash) && text(r.NativeIdentityHash) && text(r.Actor) && text(r.EventActor) && text(string(r.FrameStage)) && text(string(r.EventKind)) && text(string(r.Callback))
	}
	if !ref(&e.Callback) || !ref(&p.MapCallback) || !text(e.Unavailable) || !text(p.Version) || !text(p.Strategy.Version) || !text(p.Strategy.CatalogHash) || !text(p.Strategy.Base) {
		return nil
	}
	for _, s := range p.Strategy.Overlays {
		if budget < 3 {
			return nil
		}
		budget -= 3
		if !text(s) {
			return nil
		}
	}
	next, explore := *e, *p
	explore.Strategy.Overlays = slices.Clone(p.Strategy.Overlays)
	next.Explore = &explore
	return &next
}
