package ai

import "context"

const DiplomaticHistoryPageVersion2 = "ctp2-ai-own-diplomatic-history-v2"

type PersistentDiplomaticHistorySource interface {
	DiplomaticObservationHistoryV2(context.Context, int64, string, int64, DiplomaticHistoryCursor, int) (DiplomaticHistoryPage, error)
}
