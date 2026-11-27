package engine

import (
	"slices"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// GovernmentChooserRules copies the pinned eligibility facts without lending
// the inspector's shared static graph to a mutable controller projection.
func (i *Inspector) GovernmentChooserRules() []rules.RuntimeGovernmentDefinition {
	if i == nil || i.runtime == nil {
		return nil
	}
	var out []rules.RuntimeGovernmentDefinition
	for _, g := range i.runtime.Governments {
		row := rules.RuntimeGovernmentDefinition{ID: g.ID, EnableAdvanceID: g.EnableAdvanceID, TooManyCitiesThreshold: g.TooManyCitiesThreshold}
		if g.Eligibility != nil {
			e := *g.Eligibility
			e.ObsoleteBy = slices.Clone(e.ObsoleteBy)
			row.Eligibility = &e
		}
		out = append(out, row)
	}
	return out
}

type ResearchChooserRules struct {
	Advances                []rules.RuntimeAdvanceDefinition
	Available               []string
	ResearchCommandsVersion string
	ResearchStopsVersion    string
	PlayerIndexVersion      string
}

// ResearchChooserFor binds the source-indexed preference mask and the distinct
// manual legal choices to the same owner's nation and inspector rules.
func (i *Inspector) ResearchChooserFor(actor string) ResearchChooserRules {
	if i == nil || i.runtime == nil {
		return ResearchChooserRules{}
	}
	r := i.runtime
	out := ResearchChooserRules{ResearchCommandsVersion: r.ResearchCommandsVersion, ResearchStopsVersion: r.ResearchStopsVersion, PlayerIndexVersion: r.PlayerIndexVersion}
	n := nationForID(&i.state, nationForPlayer(i.state, actor))
	for _, a := range r.Advances {
		out.Advances = append(out.Advances, rules.RuntimeAdvanceDefinition{ID: a.ID, SourceIndex: a.SourceIndex})
		if n != nil && CanResearchAdvance(*n, *r, a.ID) {
			out.Available = append(out.Available, a.ID)
		}
	}
	sort.Strings(out.Available)
	return out
}
