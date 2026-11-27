package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/commandview"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/commandmint"
)

// LockedCommandSight retains the actual before-image for the ordinary geometry
// comparison. Neither the world nor borrowed hidden fog rows leave visibility.
type LockedCommandSight struct {
	before engine.State
}

func ReadLockedCommandSight(owner actorbatch.Owner, d *engine.LockedNativeDecision) (*LockedCommandSight, error) {
	before, fog, err := engine.ProjectLockedCommandSight(owner, d, commandview.New(commandmint.New(), func(s engine.State) (*LockedCommandSight, []engine.FogObservation, error) {
		updated, err := updateAdmittedFog(s)
		if err != nil {
			return nil, nil, err
		}
		return &LockedCommandSight{before: updated}, updated.Fog, nil
	}))
	if err != nil {
		return nil, err
	}
	before.before.Fog = fog
	return before, nil
}
func (b *LockedCommandSight) Fog() []engine.FogObservation { return b.before.Fog }
func (b *LockedCommandSight) Observe(owner actorbatch.Owner, inspector *engine.CommandObservationInspection, kind, viewer string) (engine.State, []byte, error) {
	return ObserveLockedCommand(owner, b.before, inspector, kind, viewer)
}
func (b *LockedCommandSight) Finish(next engine.State, kind, viewer string) (engine.State, []byte, error) {
	return CommandObservation(b.before, next, kind, viewer)
}
