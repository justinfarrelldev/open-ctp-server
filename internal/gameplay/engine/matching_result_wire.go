package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Private to the writer. Both OpenSchedule and EncodeSchedule admit canonical
// bounded bytes for this immutable coordinator. Next/Resolve return a new
// coordinator; its result starts with no wire and takes the ordinary encoder.
type matchingResultWire struct {
	schedule   *retail.Schedule
	checkpoint passCheckpoint
	digest     string
}

func openMatchingResult(ctx context.Context, checkpoint passCheckpoint, digest string, id retail.ScheduleIdentity) (matchingResultWire, error) {
	s, err := retail.OpenSchedule(ctx, checkpoint.raw, digest, id)
	if err != nil {
		return matchingResultWire{}, err
	}
	return matchingResultWire{schedule: s, checkpoint: checkpoint, digest: digest}, nil
}

func (r *matchingResultWire) encode() error {
	if r.checkpoint.present {
		return nil
	}
	raw, digest, err := retail.EncodeSchedule(r.schedule)
	if err == nil {
		r.checkpoint, r.digest = freezePassCheckpoint(raw), digest
	}
	return err
}
