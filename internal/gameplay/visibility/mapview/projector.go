// Package mapview lets engine name the closed projector without importing
// visibility (which depends on engine). A zero Projector cannot invoke code.
package mapview

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/mapmint"

type Projector[S, H, V any] struct{ project func(S, H) (V, bool, error) }

func New[S, H, V any](token mapmint.Token, project func(S, H) (V, bool, error)) Projector[S, H, V] {
	if !token.Valid() {
		return Projector[S, H, V]{}
	}
	return Projector[S, H, V]{project}
}
func (p Projector[S, H, V]) Project(s S, h H) (V, bool, error) {
	if p.project == nil {
		var zero V
		return zero, false, nil
	}
	return p.project(s, h)
}
