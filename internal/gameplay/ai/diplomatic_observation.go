package ai

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const DiplomaticHistoryPageVersion = "ctp2-ai-own-diplomatic-history-v1"

var ErrDiplomaticHistoryGap = errors.New("owned diplomatic history incomplete")

type DiplomaticHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type DiplomaticHistoryEntry struct {
	Sequence    int64                          `json:"sequence"`
	Revision    int64                          `json:"revision"`
	Observation engine.AIDiplomaticObservation `json:"observation"`
}
type DiplomaticHistoryPage struct {
	Schema          string                   `json:"schema"`
	GameID          int64                    `json:"game_id"`
	PlayerID        string                   `json:"player_id"`
	RulesHash       string                   `json:"rules_hash"`
	CatalogHash     string                   `json:"catalog_hash"`
	ThroughSequence int64                    `json:"through_sequence"`
	From            DiplomaticHistoryCursor  `json:"from"`
	Next            DiplomaticHistoryCursor  `json:"next"`
	Complete        bool                     `json:"complete"`
	Diplomacy       []DiplomaticHistoryEntry `json:"diplomacy"`
}
type DiplomaticHistorySource interface {
	DiplomaticObservationHistory(context.Context, int64, string, int64, DiplomaticHistoryCursor, int) (DiplomaticHistoryPage, error)
}
