package service

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type timedCommandObservation struct {
	meter        *commandMeter
	before       engine.State
	sight        *visibility.LockedCommandSight
	kind, viewer string
	observed     *engine.State
	projection   []byte
	err          error
}

func (o *timedCommandObservation) lockedObserver() func(*engine.CommandObservationInspection) {
	if !o.meter.builtinClock {
		return nil
	}
	return func(i *engine.CommandObservationInspection) {
		o.meter.step(&o.meter.metric.Visibility)
		var next engine.State
		var projection []byte
		var err error
		if o.sight != nil {
			next, projection, err = o.sight.Observe(batchowner.Locked(), i, o.kind, o.viewer)
		} else {
			next, projection, err = visibility.ObserveLockedCommand(batchowner.Locked(), o.before, i, o.kind, o.viewer)
		}
		o.observed, o.projection, o.err = &next, projection, err
	}
}

func (o *timedCommandObservation) finish(next engine.State) (engine.State, []byte, error) {
	if o.observed != nil {
		return *o.observed, o.projection, o.err
	}
	// An injected clock may run arbitrary code. Admit the world after the poll.
	o.meter.step(&o.meter.metric.Visibility)
	if o.sight != nil {
		return o.sight.Finish(next, o.kind, o.viewer)
	}
	return visibility.CommandObservation(o.before, next, o.kind, o.viewer)
}
