package ai

import (
	"context"
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const CityHistoryPageVersion = "ctp2-ai-owned-city-history-v1"
const MaxCityHistoryPageEntries = 128

var ErrCityHistoryGap = errors.New("owned AI city history is incomplete")

// ActorOrdinal=-1 means this parent sequence has been fully consumed. Otherwise
// it is the last consumed OWN entry, never a canonical global/foreign ordinal.
// The initial cursor is {Sequence:0, ActorOrdinal:-1}; zero-value is invalid.
type CityHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type CityHistoryEntry struct {
	Sequence    int64                    `json:"sequence"`
	Revision    int64                    `json:"revision"`
	Observation engine.AICityObservation `json:"observation"`
}
type CityHistoryPage struct {
	Schema          string             `json:"schema"`
	GameID          int64              `json:"game_id"`
	PlayerID        string             `json:"player_id"`
	RulesHash       string             `json:"rules_hash"`
	CatalogHash     string             `json:"catalog_hash"`
	ThroughSequence int64              `json:"through_sequence"`
	From            CityHistoryCursor  `json:"from"`
	Next            CityHistoryCursor  `json:"next"`
	Complete        bool               `json:"complete"`
	Cities          []CityHistoryEntry `json:"cities"`
}

// This is read authority for one actor's already-authorized observations, not
// permission to mutate the world or a separate mutable checkpoint store.
type CityHistorySource interface {
	CityObservationHistory(context.Context, int64, string, int64, CityHistoryCursor, int) (CityHistoryPage, error)
}
