package ai

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const PhysicalBodyHistoryPageVersion = "ctp2-ai-owned-command-physical-body-history-v1"

var ErrPhysicalBodyHistoryGap = errors.New("owned AI physical body history is incomplete")

// A distinct family cursor cannot accidentally resume city/production ordinals.
// As with the other families, {0,-1} is initial; a zero-value cursor is invalid.
type PhysicalBodyHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type PhysicalBodyHistoryEntry struct {
	Sequence    int64                            `json:"sequence"`
	Revision    int64                            `json:"revision"`
	Observation engine.AIPhysicalBodyObservation `json:"observation"`
}
type PhysicalBodyHistoryPage struct {
	Schema          string                     `json:"schema"`
	GameID          int64                      `json:"game_id"`
	PlayerID        string                     `json:"player_id"`
	RulesHash       string                     `json:"rules_hash"`
	CatalogHash     string                     `json:"catalog_hash"`
	ThroughSequence int64                      `json:"through_sequence"`
	From            PhysicalBodyHistoryCursor  `json:"from"`
	Next            PhysicalBodyHistoryCursor  `json:"next"`
	Complete        bool                       `json:"complete"`
	Bodies          []PhysicalBodyHistoryEntry `json:"bodies"`
}
type PhysicalBodyHistorySource interface {
	PhysicalBodyObservationHistory(context.Context, int64, string, int64, PhysicalBodyHistoryCursor, int) (PhysicalBodyHistoryPage, error)
}
