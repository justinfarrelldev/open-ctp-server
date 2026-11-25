package visibility

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSnapshotPublishesExplicitGlobalPollutionAvailabilityNotTileAggregate(t *testing.T) {
	state := fixtureState()
	state.Tiles[2].Pollution = 99999
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	var observation struct {
		Version     string `json:"version"`
		Status      string `json:"status"`
		Revision    int64  `json:"revision"`
		RulesHash   string `json:"rules_hash"`
		Level       *int64 `json:"level"`
		NextTrigger *int64 `json:"next_trigger"`
	}
	if err := json.Unmarshal(fields["global_pollution"], &observation); err != nil {
		t.Fatal("snapshot has no authoritative pollution availability contract", err)
	}
	if observation.Version != engine.GlobalPollutionObservationVersion || !projection.Contract.Features["global_pollution_observation"] {
		t.Fatal("versioned public pollution contract not advertised")
	}
	if observation.Status != "unavailable" || observation.Level != nil || observation.NextTrigger != nil || observation.Revision != state.Revision || observation.RulesHash != state.Rules.ContentHash {
		t.Fatal("legacy hidden terrain became fabricated global meter/zero", observation)
	}
}
