package ai

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Requested-cell positive knowledge is a prospective SITE predicate only.
// Actual unit/order/body permission must be advertised and revalidated on arrival.
type SettlementSiteBatch struct {
	Identity ControllerIdentity               `json:"identity"`
	Revision int64                            `json:"revision"`
	Turn     int                              `json:"turn"`
	Sites    []visibility.SettlementSiteQuote `json:"sites"`
}
type SettlementSiteSource interface {
	SettlementSites(context.Context, int64, string, int64, []string) (SettlementSiteBatch, error)
}
