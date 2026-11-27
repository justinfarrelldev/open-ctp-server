// Package commandview names the visibility-only pre-command read at the engine boundary.
package commandview

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/commandmint"

type Projector[S, R, F any] struct{ project func(S) (R, []F, error) }

func New[S, R, F any](t commandmint.Token, p func(S) (R, []F, error)) Projector[S, R, F] {
	if !t.Valid() {
		return Projector[S, R, F]{}
	}
	return Projector[S, R, F]{p}
}
func (p Projector[S, R, F]) Project(s S) (R, []F, bool, error) {
	if p.project == nil {
		var r R
		return r, nil, false, nil
	}
	r, f, e := p.project(s)
	return r, f, true, e
}
