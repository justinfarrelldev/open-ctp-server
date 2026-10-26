package game

import (
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A localhost game with one human and AI opponents is a retail singleplayer
// launch. Multiple humans use GameSettings::GetAlienEndGame's network restriction,
// independently of transport (all commands still use the ordinary server gateway).
func runtimePinForRoster(pin engine.RulesPin, players []GamePlayer) (engine.RulesPin, error) {
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if runtime.Family != "retail" {
		return pin, nil
	}
	humans := 0
	for _, p := range players {
		if p.Controller != engine.ControllerAI {
			humans++
		}
	}
	if humans == 1 {
		return pin, nil
	}
	runtime.NetworkGame = true
	victories := make([]rules.RuntimeVictory, 0, len(runtime.Victory))
	for _, v := range runtime.Victory {
		if v.ID != "science_gaia_controller" {
			victories = append(victories, v)
		}
	}
	if len(victories) == 0 {
		return engine.RulesPin{}, fmt.Errorf("%w: Gaia-only victory is unavailable in multiplayer", errStartingAdvanceSetup)
	}
	runtime.Victory = victories
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if _, err := rules.CompileRuntime(definitions, hash); err != nil {
		return engine.RulesPin{}, err
	}
	return engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: json.RawMessage(definitions)}, nil
}
