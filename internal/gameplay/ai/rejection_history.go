package ai

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const RejectionHistoryPageVersion = "ctp2-ai-owned-command-rejection-history-v1"

var ErrRejectionHistoryGap = errors.New("owned AI command rejection history is incomplete")

// A distinct family cursor cannot accidentally resume city/production ordinals.
// As with the other families, {0,-1} is initial; a zero-value cursor is invalid.
type RejectionHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type RejectionHistoryEntry struct {
	Sequence    int64                         `json:"sequence"`
	Revision    int64                         `json:"revision"`
	Observation engine.AIRejectionObservation `json:"observation"`
}
type RejectionHistoryPage struct {
	Schema          string                  `json:"schema"`
	GameID          int64                   `json:"game_id"`
	PlayerID        string                  `json:"player_id"`
	RulesHash       string                  `json:"rules_hash"`
	CatalogHash     string                  `json:"catalog_hash"`
	ThroughSequence int64                   `json:"through_sequence"`
	From            RejectionHistoryCursor  `json:"from"`
	Next            RejectionHistoryCursor  `json:"next"`
	Complete        bool                    `json:"complete"`
	Rejections      []RejectionHistoryEntry `json:"rejections"`
}
type RejectionHistorySource interface {
	RejectionObservationHistory(context.Context, int64, string, int64, RejectionHistoryCursor, int) (RejectionHistoryPage, error)
}
