package ai

import "context"

const NativeDiplomaticHistoryPageVersion = "ctp2-ai-own-diplomatic-history-v3"

type NativeDiplomaticHistorySource interface {
	DiplomaticObservationHistoryV3(context.Context, int64, string, int64, DiplomaticHistoryCursor, int) (DiplomaticHistoryPage, error)
}
