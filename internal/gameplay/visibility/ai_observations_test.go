package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

func TestCanonicalAICityHistoryNeverEntersViewerEventEnvelope(t *testing.T) {
	canonical := engine.Event{SchemaVersion: engine.EventSchemaV1, Sequence: 3, Type: "turn.resolved", AIObservations: &engine.AIObservationBatch{Schema: engine.AIObservationVersion, GameID: 9, Cities: []engine.AICityObservation{{PlayerID: "a", CityID: "PRIVATE_INTERMEDIATE_CITY_CANARY", Population: 999, Kind: engine.AICityPopulationChanged}}}}
	canonical.AIObservations.ProductionSchema = engine.AIProductionObservationVersion
	canonical.AIObservations.Production = []engine.AIProductionObservation{{PlayerID: "a", CityID: "PRIVATE_QUEUE_CANARY", EntryID: "PRIVATE_ENTRY_CANARY", CommandID: "PRIVATE_COMMAND_CANARY"}}
	for _, eventType := range []string{"turn.resolved", "production.queued"} {
		canonical.Type = eventType
		raw, err := json.Marshal(canonical)
		if err != nil {
			t.Fatal(err)
		}
		for _, player := range []int64{1, 2} {
			body, err := (Projector{}).ProjectEvent(events.Viewer{GameID: 9, PlayerID: player}, events.Event{Type: eventType, Sequence: 3, Revision: 3, PayloadJSON: raw})
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(body, []byte("CANARY")) || bytes.Contains(body, []byte("ai_observations")) {
				t.Fatal("canonical private actor city/production history leaked through SSE")
			}
		}
	}
}
