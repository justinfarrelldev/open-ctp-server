package ai

import (
	"context"
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const ProductionHistoryPageVersion = "ctp2-ai-owned-production-history-v1"

var ErrProductionHistoryGap = errors.New("owned AI production history is incomplete")

// Separate family cursor type prevents accidental city/queue ordinal reuse.
// -1 consumes its entire parent; initial cursor is {0,-1}, never zero-value.
type ProductionHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type ProductionHistoryEntry struct {
	Sequence    int64                          `json:"sequence"`
	Revision    int64                          `json:"revision"`
	Observation engine.AIProductionObservation `json:"observation"`
}
type ProductionHistoryPage struct {
	Schema          string                   `json:"schema"`
	GameID          int64                    `json:"game_id"`
	PlayerID        string                   `json:"player_id"`
	RulesHash       string                   `json:"rules_hash"`
	CatalogHash     string                   `json:"catalog_hash"`
	ThroughSequence int64                    `json:"through_sequence"`
	From            ProductionHistoryCursor  `json:"from"`
	Next            ProductionHistoryCursor  `json:"next"`
	Complete        bool                     `json:"complete"`
	Production      []ProductionHistoryEntry `json:"production"`
}
type ProductionHistorySource interface {
	ProductionObservationHistory(context.Context, int64, string, int64, ProductionHistoryCursor, int) (ProductionHistoryPage, error)
}
