package ai

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const NativeLifecycleHistoryPageVersion = "ctp2-ai-own-native-lifecycle-history-v1"

var ErrNativeLifecycleHistoryGap = errors.New("native owned lifecycle history is incomplete")

type NativeLifecycleHistoryCursor struct {
	Sequence     int64 `json:"sequence"`
	ActorOrdinal int   `json:"actor_ordinal"`
}
type NativeLifecycleHistoryEntry struct {
	Sequence    int64                             `json:"sequence"`
	Revision    int64                             `json:"revision"`
	Observation engine.NativeLifecycleObservation `json:"observation"`
}
type NativeLifecycleHistoryPage struct {
	Schema          string                        `json:"schema"`
	GameID          int64                         `json:"game_id"`
	PlayerID        string                        `json:"player_id"`
	RulesHash       string                        `json:"rules_hash"`
	CatalogHash     string                        `json:"catalog_hash"`
	ThroughSequence int64                         `json:"through_sequence"`
	From            NativeLifecycleHistoryCursor  `json:"from"`
	Next            NativeLifecycleHistoryCursor  `json:"next"`
	Complete        bool                          `json:"complete"`
	Mutations       []NativeLifecycleHistoryEntry `json:"mutations"`
}
type NativeLifecycleHistorySource interface {
	NativeLifecycleObservationHistory(context.Context, int64, string, int64, NativeLifecycleHistoryCursor, int) (NativeLifecycleHistoryPage, error)
}
