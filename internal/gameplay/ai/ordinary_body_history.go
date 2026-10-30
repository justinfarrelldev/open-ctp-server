package ai

import (
	"context"
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const OrdinaryBodyHistoryPageVersion = "ctp2-ai-owned-ordinary-body-history-v1"

var ErrOrdinaryBodyHistoryGap = errors.New("owned ordinary body history is incomplete")

type OrdinaryBodyHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type OrdinaryBodyHistoryEntry struct {
	Sequence    int64                            `json:"sequence"`
	Revision    int64                            `json:"revision"`
	Observation engine.AIOrdinaryBodyObservation `json:"observation"`
}
type OrdinaryBodyHistoryPage struct {
	Schema          string                     `json:"schema"`
	GameID          int64                      `json:"game_id"`
	PlayerID        string                     `json:"player_id"`
	RulesHash       string                     `json:"rules_hash"`
	CatalogHash     string                     `json:"catalog_hash"`
	ThroughSequence int64                      `json:"through_sequence"`
	From            OrdinaryBodyHistoryCursor  `json:"from"`
	Next            OrdinaryBodyHistoryCursor  `json:"next"`
	Complete        bool                       `json:"complete"`
	Bodies          []OrdinaryBodyHistoryEntry `json:"bodies"`
}
type OrdinaryBodyHistorySource interface {
	OrdinaryBodyObservationHistory(context.Context, int64, string, int64, OrdinaryBodyHistoryCursor, int) (OrdinaryBodyHistoryPage, error)
}
