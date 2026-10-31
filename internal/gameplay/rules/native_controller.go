package rules

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

// NativeConstructorVersion selects actual source construction, not a completed
// or activated native controller. No existing runtime or save selects it implicitly.
const NativeConstructorVersion = "ctp2-source-native-player-constructor-v1"

// NativeParticipantLifecycleVersion additionally retains actual canonical birth
// and current strategy. It is not selection/activation of a complete controller.
const NativeParticipantLifecycleVersion = "ctp2-source-native-participant-lifecycle-v1"

// RuntimeNativeController retains actual immutable source, not only a claimed
// catalog digest. Catalog is base64 in the outer rules JSON so canonicalizing
// that envelope cannot reorder the catalog's separately canonical source bytes.
// GovernmentOrder is source DB order, never canonical ID or rank order.
type RuntimeNativeController struct {
	Version         string   `json:"version"`
	CatalogHash     string   `json:"catalog_hash"`
	Catalog         []byte   `json:"catalog"`
	GovernmentOrder []string `json:"government_order"`
}

func (p *RuntimeNativeController) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeController
	var catalog json.RawMessage
	if len(raw) > 8<<20 {
		return fmt.Errorf("native constructor source exceeds bound")
	}
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "catalog_hash": &next.CatalogHash, "catalog": &catalog, "government_order": &next.GovernmentOrder}, "native constructor source"); err != nil {
		return err
	}
	var encoded string
	if err := json.Unmarshal(catalog, &encoded); err != nil {
		return fmt.Errorf("native source catalog requires base64 string: %w", err)
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("native source catalog encoding: %w", err)
	}
	next.Catalog = decoded
	if _, err := next.Program(); err != nil {
		return err
	}
	if next.GovernmentOrder == nil {
		return fmt.Errorf("native source government order unavailable")
	}
	*p = next
	return nil
}

// OriginalAIProgram exposes only owned records/effective values. Cached programs
// contain static source only, never an actor, admission seal or live observation.
var nativeControllerPrograms = newRulesCache[*OriginalAIProgram](rulesCacheEntries, rulesCacheInputBytes, func(p *OriginalAIProgram) *OriginalAIProgram { return p })

func (p *RuntimeNativeController) Program() (*OriginalAIProgram, error) {
	if p == nil || (p.Version != NativeConstructorVersion && p.Version != NativeParticipantLifecycleVersion) || !validOriginalAIHash(p.CatalogHash) || len(p.Catalog) == 0 || len(p.Catalog) > 8<<20 {
		return nil, fmt.Errorf("unsupported/unbound native constructor source")
	}
	return nativeControllerPrograms.get(p.Catalog, p.CatalogHash, func() (*OriginalAIProgram, error) {
		catalog, err := DecodeOriginalAI(p.Catalog, p.CatalogHash)
		if err != nil {
			return nil, err
		}
		return NewOriginalAIProgram(catalog)
	})
}

func validateNativeController(runtime RuntimeRules) error {
	p := runtime.NativeController
	if p == nil {
		return nil
	}
	if runtime.StartingAdvances == nil || runtime.ResearchOffers == nil || runtime.ResearchOffers.Version != OriginalResearchOfferVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != NativeEconomyVersionV2 {
		return fmt.Errorf("native constructor requires complete selected starting/research/economic mechanics")
	}
	if difficulty := runtime.DifficultyEffects(); difficulty == nil || difficulty.ControllerPolicy != ControllerNeutralDifficultyV1 {
		return fmt.Errorf("native constructor requires selected shared controller-neutral ordinary difficulty")
	}
	program, err := p.Program()
	if err != nil {
		return err
	}
	if runtime.RandomPolicy != ctp2rng.Version || runtime.PlayerIndexVersion != OriginalPlayerIndexVersion {
		return fmt.Errorf("native constructor requires shared source RNG and actual player indices")
	}
	if err := runtime.NativePersonalities.ValidateProgram(program); err != nil {
		return err
	}
	if p.Version == NativeParticipantLifecycleVersion {
		for _, civilization := range runtime.NativePersonalities.Civilizations {
			for _, personality := range []string{civilization.Male, civilization.Female} {
				if _, err := program.InitialStrategicPolicy(personality); err != nil {
					return err
				}
			}
		}
	}
	if p.GovernmentOrder == nil || len(p.GovernmentOrder) < 2 || len(p.GovernmentOrder) != len(runtime.Governments) {
		return fmt.Errorf("native constructor needs complete source government order")
	}
	seen := map[string]bool{}
	for _, id := range p.GovernmentOrder {
		government, ok := runtime.Government(id)
		if !ok || seen[id] {
			return fmt.Errorf("native constructor government is foreign/duplicated")
		}
		if _, exact := government.Fiscal.ExactSciencePercent(); !exact {
			return fmt.Errorf("native constructor government requires exact source science fraction")
		}
		seen[id] = true
	}
	catalog, err := DecodeOriginalAI(p.Catalog, p.CatalogHash)
	if err != nil {
		return err
	}
	for _, refs := range catalog.References {
		for _, id := range refs.IDs {
			known := false
			switch refs.Kind {
			case "Unit":
				_, known = runtime.Unit(id)
			case "Government":
				_, known = runtime.Government(id)
			case "Advance":
				_, known = runtime.Advance(id)
			case "Building", "Wonder":
				for _, row := range runtime.Production {
					if row.ID == id && ((refs.Kind == "Building" && row.Kind == "building") || (refs.Kind == "Wonder" && row.Kind == "wonder")) {
						known = true
						break
					}
				}
			case "TerrainImprovement":
				for _, row := range runtime.TerrainImprovements {
					if row.ID == id {
						known = true
						break
					}
				}
			case "Order":
				for _, row := range runtime.Orders {
					if row.ID == id {
						known = true
						break
					}
				}
			default:
				return fmt.Errorf("native constructor catalog has unsupported reference kind %q", refs.Kind)
			}
			if !known {
				return fmt.Errorf("native source reference %s/%s is outside actual runtime", refs.Kind, id)
			}
		}
	}
	return nil
}

// Validate the original input as well as its canonical form: duplicate/escaped
// or case-folded opt-ins and record-wrapper declarations must not disappear in
// generic map decoding. Nil legacy absence remains omitted, not explicit null.
func validateNativeControllerJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen, records := false, false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "records" {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_controller") {
			continue
		}
		if seen || key != "native_controller" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null native constructor declaration")
		}
		seen = true
		var p RuntimeNativeController
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
	}
	if records && seen {
		return fmt.Errorf("native constructor requires explicit runtime projection")
	}
	return nil
}
