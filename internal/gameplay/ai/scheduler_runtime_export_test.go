package ai

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Test-only export for external-package acceptance through the REAL service
// gateway, avoiding an ai -> service production dependency or copied fixtures.
func SchedulerRuntimeFixtureForPostgresTest(t *testing.T, strategies ...string) (engine.State, *SettlementRuntimePolicy) {
	return schedulerRuntimeFixture(t, strategies...)
}
