package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A writable projection can contain nested rule records. Own one compiled
// graph per projection, rechecking exact bytes on each read because context
// callbacks between display calculations can mutate borrowed definitions.
type projectionRules struct {
	definitions, hash string
	runtime           *rules.RuntimeRules
}

func (p *projectionRules) compile(pin engine.RulesPin) (*rules.RuntimeRules, error) {
	if len(pin.Definitions) == 0 || string(pin.Definitions) == "null" {
		return nil, nil
	}
	if p.runtime != nil && p.hash == pin.ContentHash && p.definitions == string(pin.Definitions) {
		return p.runtime, nil
	}
	r, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		return nil, err
	}
	p.hash = pin.ContentHash
	p.definitions = string(pin.Definitions)
	p.runtime = &r
	return &r, nil
}
