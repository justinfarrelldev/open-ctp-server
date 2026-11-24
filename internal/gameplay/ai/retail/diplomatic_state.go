package retail

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

type DiplomaticStateObservation = diplomacy.DiplomaticStateObservation
type DiplomaticStateSelection = diplomacy.DiplomaticStateSelection

func SelectDiplomaticState(ctx context.Context, i DiplomaticStateObservation) (DiplomaticStateSelection, error) {
	return diplomacy.SelectDiplomaticState(ctx, i)
}
