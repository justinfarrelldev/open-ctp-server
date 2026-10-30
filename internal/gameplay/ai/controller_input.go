package ai

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ControllerInput is a viewer projection plus this actor's private progress.
// The adapter exposes no canonical state or foreign controller work. Producers
// must still derive their saved work from authorized observations; the opaque
// envelope alone cannot prove their behavior. Version is empty for legacy saves;
// this does not activate a new decision policy. CatalogHash identifies data, not
// authenticated retail bytes.
type ControllerInput struct {
	diplomaticAdmission *diplomaticSourceAdmission
	Projection          visibility.Projection
	GameID              int64
	EventSequence       int64
	Version             string
	RulesHash           string
	CatalogHash         string
	Work                *engine.AIPlayerWork
}

type ControllerInputSource interface {
	ControllerInput(context.Context, int64, string) (ControllerInput, error)
}
