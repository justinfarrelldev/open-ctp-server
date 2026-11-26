package goalpolicy

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
	"sync/atomic"
)

// A single immutable entry covers the usual many actors of one ruleset.
// Rebinding another ruleset is harmless. No world, current strategy, work or
// observer facts enter this cache. The external OrderPin is mutable even when
// it claims the correct content hash, so compare all its fields on every hit.
type goalBindingEntry struct {
	program  *rules.OriginalAIProgram
	pin      OrderPin
	policies OriginalGoalPolicies
}

var latestGoalBinding atomic.Pointer[goalBindingEntry]

func cachedGoalBinding(program *rules.OriginalAIProgram, pin OrderPin) *OriginalGoalPolicies {
	e := latestGoalBinding.Load()
	if e == nil || program == nil || e.program != program || e.policies.catalogHash != program.ContentHash() || pin.ContentHash != e.pin.ContentHash || pin.OrderSchemaVersion != e.pin.OrderSchemaVersion || pin.OrderSourceSHA256 != e.pin.OrderSourceSHA256 || !slices.EqualFunc(pin.Orders, e.pin.Orders, sameOrder) {
		return nil
	}
	owned := e.policies
	return &owned
}
func sameOrder(a, b rules.RuntimeOrderDefinition) bool {
	return a.ID == b.ID && a.SourceIndex == b.SourceIndex && a.Gold == b.Gold && a.Move == b.Move && a.EventName == b.EventName && a.IsTeleport == b.IsTeleport && a.IsTarget == b.IsTarget && a.GLHidden == b.GLHidden && (a.Range == nil) == (b.Range == nil) && (a.Range == nil || *a.Range == *b.Range) && slices.Equal(a.TargetPretest, b.TargetPretest) && slices.Equal(a.UnitPretest, b.UnitPretest)
}
func rememberGoalBinding(program *rules.OriginalAIProgram, pin OrderPin, p *OriginalGoalPolicies) {
	owned := make([]rules.RuntimeOrderDefinition, len(pin.Orders))
	for i, v := range pin.Orders {
		owned[i] = cloneOriginalOrderPolicy(v)
	}
	pin.Orders = owned
	latestGoalBinding.Store(&goalBindingEntry{program, pin, *p})
}
