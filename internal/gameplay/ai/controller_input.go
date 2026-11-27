package ai

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ControllerInput is a viewer projection plus this actor's private progress.
// The adapter exposes no canonical state or foreign controller work. Producers
// must still derive their saved work from authorized observations; the opaque
// envelope alone cannot prove their behavior. Version is empty for legacy saves;
// this does not activate a new decision policy. CatalogHash identifies data, not
// authenticated retail bytes.
type ControllerInput struct {
	// Numeric own-economy reader from the SAME prepared snapshot, never State
	// or callback/body authority. Engine execution recomputes it under CAS.
	NativeEconomicSource EconomicForecastSource `json:"-"`
	// Own pending task data from the same prepared source snapshot; no grant.
	NativeMatchingTask         *engine.NativeSourceMatchingTask         `json:"-"`
	NativeStrategicOpportunity *engine.NativeStrategicOpportunity       `json:"-"`
	NativeBombardOpportunity   *engine.NativeSourceBombardOpportunity   `json:"-"`
	NativeRefuelOpportunity    *engine.NativeSourceRefuelOpportunity    `json:"-"`
	NativeProposalTask         *engine.NativeSourceProposalTask         `json:"-"`
	NativeProposalResponseTask *engine.NativeSourceProposalResponseTask `json:"-"`
	NativeWarDeclaration       bool                                     `json:"-"`
	NativeProposalWaiting      bool                                     `json:"-"`
	diplomaticAdmission        *diplomaticSourceAdmission
	nativeSliderSelection      *engine.EconomicSocialSettings
	// NativeProgram is owned static source only; it contains no live state or
	// admission authority. Empty profile/program retains the legacy policy.
	NativeSourceEventsVersion string                                `json:"-"`
	SourceCallback            *engine.NativeSourceCallbackReference `json:"-"`
	NativeProfile             string                                `json:"-"`
	NativeProgram             *rules.OriginalAIProgram              `json:"-"`
	Projection                visibility.Projection
	GameID                    int64
	EventSequence             int64
	Version                   string
	RulesHash                 string
	CatalogHash               string
	Work                      *engine.AIPlayerWork
}

type ControllerInputSource interface {
	ControllerInput(context.Context, int64, string) (ControllerInput, error)
}
