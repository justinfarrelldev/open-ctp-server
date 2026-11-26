package engine

import (
	"slices"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Reuse static check results only for a validated source closure. Sources in the runtime can be
// replaced while retaining the claimed hash; compare the entire ordered file
// list against a private copy. No session, world or action is cached.
type scriptAbsenceQuery struct {
	event        string
	registration bool
}

var scriptAbsences struct {
	sync.RWMutex
	profile rules.RuntimeCombatModifierAbsence
	proven  map[scriptAbsenceQuery]bool
}

func sameScripts(a, b *rules.RuntimeCombatModifierAbsence) bool {
	return a.Version == b.Version && a.Root == b.Root && a.SourceHash == b.SourceHash && slices.Equal(a.Files, b.Files)
}

func scriptsExclude(r *rules.RuntimeRules, q scriptAbsenceQuery, check func(*rules.RuntimeCombatModifierAbsence, string) bool) bool {
	if r == nil || r.CombatModifierAbsence == nil {
		return false
	}
	p := r.CombatModifierAbsence
	scriptAbsences.RLock()
	value, known := scriptAbsences.proven[q]
	hit := known && sameScripts(p, &scriptAbsences.profile)
	scriptAbsences.RUnlock()
	if hit {
		return value
	}
	if rules.ValidateCombatModifierAbsence(p) != nil {
		return false
	}
	value = check(p, q.event)
	if len(q.event) > 128 {
		return value
	}
	scriptAbsences.Lock()
	defer scriptAbsences.Unlock()
	if !sameScripts(p, &scriptAbsences.profile) {
		scriptAbsences.profile = *p
		scriptAbsences.profile.Files = slices.Clone(p.Files)
		scriptAbsences.proven = nil
	}
	if len(scriptAbsences.proven) >= 128 || scriptAbsences.proven == nil {
		scriptAbsences.proven = make(map[scriptAbsenceQuery]bool)
	}
	scriptAbsences.proven[q] = value
	return value
}
