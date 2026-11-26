package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// One immutable program for the lifetime of a read. Only pinned record
// classifications live here, never a goal, map observation, or clock check.
// Do not fold the ID: position writers additionally require exact spelling.
type schedulerCatalogScan struct {
	program   *rules.OriginalAIProgram
	positions map[positionCatalogKey]positionDefinition
	unranked  map[string]unrankedTargetFacts
}
type positionCatalogKey struct {
	id       string
	callback NativeSourceCallbackKind
}
type positionDefinition struct {
	row   rules.OriginalAIRecordView
	known bool
}
type unrankedTargetFacts struct{ known, unexplored, city bool }

func newSchedulerCatalogScan(program *rules.OriginalAIProgram) schedulerCatalogScan {
	return schedulerCatalogScan{program: program, positions: make(map[positionCatalogKey]positionDefinition), unranked: make(map[string]unrankedTargetFacts)}
}
func (s *schedulerCatalogScan) position(id string, cb NativeSourceCallbackKind) (rules.OriginalAIRecordView, bool) {
	k := positionCatalogKey{id, cb}
	p, hit := s.positions[k]
	if !hit {
		p.row, p.known = nativePositionGoalDefinition(s.program, id, cb)
		s.positions[k] = p
	}
	return p.row, p.known
}
func (s *schedulerCatalogScan) unrankedTarget(id string) unrankedTargetFacts {
	if f, ok := s.unranked[id]; ok {
		return f
	}
	row, known := s.program.RecordView("Goal", id)
	targets := row.Values("TargetType")
	_, city := nativeOwnerCityGoalDefinition(s.program, id)
	f := unrankedTargetFacts{known: known, unexplored: len(targets) == 1 && targets[0] == "Unexplored", city: city}
	s.unranked[id] = f
	return f
}
