package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeUnitHealthVersion = rules.NativeUnitHealthVersion

var ErrNativeUnitHealthUnavailable = errors.New("native exact unit health unavailable")

// Current is the only exact HP authority under the selected profile. Health is
// a ceiling compatibility mirror so a living fractional unit never looks dead.
// Native death/damage/readiness use Current, never this integer display mirror.
type NativeUnitHealth struct {
	Version string  `json:"version"`
	Current float64 `json:"current"`
	// Actual k_UDF_IS_PROFESSIONAL, not DB SpecialForces or a legacy guess.
	Professional *bool `json:"professional,omitempty"`
}

func validNativeUnitHealth(p *NativeUnitHealth) bool {
	return p != nil && p.Version == NativeUnitHealthVersion && p.Current >= 0 && p.Current <= math.MaxInt32 && !math.IsNaN(p.Current) && !math.IsInf(p.Current, 0)
}
func (p *NativeUnitHealth) UnmarshalJSON(raw []byte) error {
	type plain NativeUnitHealth
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if !validNativeUnitHealth((*NativeUnitHealth)(&next)) {
		return ErrNativeUnitHealthUnavailable
	}
	*p = NativeUnitHealth(next)
	return nil
}
func CurrentUnitHealth(unit Unit) (float64, error) {
	if unit.ExactHealth != nil || !validNativeUnitHealth(unit.NativeHealth) {
		return 0, ErrNativeUnitHealthUnavailable
	}
	return unit.NativeHealth.Current, nil
}
func SetNativeUnitHealth(unit *Unit, current float64) error {
	if unit == nil || unit.NativeHealth == nil || unit.ExactHealth != nil {
		return ErrNativeUnitHealthUnavailable
	}
	next := *cloneNativeUnitHealth(unit.NativeHealth)
	next.Current = current
	if !validNativeUnitHealth(&next) {
		return fmt.Errorf("invalid native exact HP transition")
	}
	unit.NativeHealth = &next
	unit.Health = int(math.Ceil(current))
	return nil
}

// Only legacy units without the selected exact profile use integer mechanics.
// Selected-state admission/real birth hooks require native Current first.
func unitCurrentHealth(unit Unit) float64 {
	if unit.NativeHealth != nil {
		return unit.NativeHealth.Current
	}
	if unit.ExactHealth != nil {
		return unit.ExactHealth.Current
	}
	return float64(unit.Health)
}

func cloneNativeUnitHealth(p *NativeUnitHealth) *NativeUnitHealth {
	if p == nil {
		return nil
	}
	next := *p
	if p.Professional != nil {
		professional := *p.Professional
		next.Professional = &professional
	}
	return &next
}
func nativeUnitMaximumHealth(state State, unit Unit, runtime *rules.RuntimeRules) (float64, error) {
	if runtime == nil || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion {
		return 0, ErrNativeUnitHealthUnavailable
	}
	player, exists := playerByIDValue(state, unit.OwnerID)
	if !exists || nationForID(&state, player.NationID) == nil {
		return 0, ErrNativeUnitHealthUnavailable
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.NativeHealth == nil {
		return 0, ErrNativeUnitHealthUnavailable
	}
	bonus := int64(ownerWonderEffectSum(state, unit.OwnerID, EffectIncreaseHP)) + int64(ownerEffectSum(state, unit.OwnerID, EffectIncreaseHP))
	maximum := int64(definition.NativeHealth.Maximum) + bonus
	if maximum <= 0 || maximum > math.MaxInt32 {
		return 0, fmt.Errorf("native effective unit maximum HP overflow")
	}
	return float64(maximum), nil
}

// A changed owner effect changes the derived display maximum, not retained HP.
// Losing a wonder must not clamp existing double m_hp to the smaller maximum.
func refreshNativeUnitHealthMaximums(state *State, actor string, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.NativeUnitHealthVersion == "" {
		return nil
	}
	for n := range state.Units {
		unit := &state.Units[n]
		if unit.OwnerID != actor {
			continue
		}
		if _, err := CurrentUnitHealth(*unit); err != nil {
			return err
		}
		maximum, err := nativeUnitMaximumHealth(*state, *unit, runtime)
		if err != nil {
			return err
		}
		unit.MaxHealth = int(maximum)
	}
	return nil
}

// Called only from NativePhysicalUnitAppended AFTER actual append and destination
// preflight, BEFORE the sole source unit array records that new identity.
func initializeNativeUnitHealthAtBirth(state *State, unit *Unit) error {
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeUnitHealthVersion == "" {
		return nil
	}
	if unit.NativeHealth != nil || unit.ExactHealth != nil {
		return fmt.Errorf("native unit birth cannot import existing HP")
	}
	maximum, err := nativeUnitMaximumHealth(*state, *unit, runtime)
	if err != nil {
		return err
	}
	professional := false // UnitData::Create: m_flags=0, before any SetIsProfessional callback.
	unit.NativeHealth = &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: maximum, Professional: &professional}
	unit.IsProfessional = false
	unit.Health, unit.MaxHealth = int(math.Ceil(maximum)), int(math.Ceil(maximum))
	return nil
}
func validateNativeUnitHealthState(state State, admitted ...*rules.RuntimeRules) error {
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	return validateNativeUnitHealthWithRuntime(state, runtime)
}

func validateNativeUnitHealthWithRuntime(state State, runtime *rules.RuntimeRules) error {
	selected := false
	if runtime != nil {
		selected = runtime.NativeUnitHealthVersion == NativeUnitHealthVersion
	}
	for _, unit := range state.Units {
		if unit.ExactHealth != nil && (selected || !validLegacyUnitHealth(unit)) {
			return fmt.Errorf("invalid/unselected legacy exact HP authority or mirror")
		}
		if !selected {
			if unit.NativeHealth != nil {
				return fmt.Errorf("unselected canonical native HP")
			}
			continue
		}
		if !validNativeUnitHealth(unit.NativeHealth) || unit.Health != int(math.Ceil(unit.NativeHealth.Current)) {
			return ErrNativeUnitHealthUnavailable
		}
		if unit.NativeHealth.Professional != nil && unit.IsProfessional != *unit.NativeHealth.Professional {
			return fmt.Errorf("native professional compatibility mirror diverged")
		}
		maximum, err := nativeUnitMaximumHealth(state, unit, runtime)
		if err != nil {
			return err
		}
		if unit.MaxHealth != int(math.Ceil(maximum)) {
			return fmt.Errorf("native HP compatibility maximum diverged")
		}
	}
	return nil
}

func validateNativeUnitHealthStateJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	arrays, found := 0, false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var field json.RawMessage
		if err := d.Decode(&field); err != nil {
			return err
		}
		if !strings.EqualFold(token.(string), "units") {
			continue
		}
		arrays++
		var units []json.RawMessage
		if json.Unmarshal(field, &units) != nil {
			continue
		}
		for _, rawUnit := range units {
			u := json.NewDecoder(bytes.NewReader(rawUnit))
			token, err := u.Token()
			if err != nil || token != json.Delim('{') {
				continue
			}
			seenNative, seenExact := false, false
			for u.More() {
				key, err := u.Token()
				if err != nil {
					return err
				}
				var value json.RawMessage
				if err := u.Decode(&value); err != nil {
					return err
				}
				name := key.(string)
				if strings.EqualFold(name, "exact_health") {
					if seenExact || name != "exact_health" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
						return fmt.Errorf("ambiguous/null legacy exact HP")
					}
					var hp LegacyExactUnitHealth
					if err := json.Unmarshal(value, &hp); err != nil {
						return err
					}
					seenExact, found = true, true
				} else if strings.EqualFold(name, "native_health") {
					if seenNative || name != "native_health" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
						return fmt.Errorf("ambiguous/null native unit HP")
					}
					var hp NativeUnitHealth
					if err := json.Unmarshal(value, &hp); err != nil {
						return err
					}
					seenNative, found = true, true
				}
			}
		}
	}
	if found && arrays > 1 {
		return fmt.Errorf("duplicate native HP unit envelope")
	}
	return nil
}

// Shared UnitData::DeductHP path. Professional/special-forces bypass is
// independently decisive; ordinary retained Readiness::GetHPModifier is NOT
// reconstructed from rounded government centis when its source cache is absent.
func applyNativeUnitDamage(state State, target *Unit, damage float64, runtime *rules.RuntimeRules) error {
	if target == nil || damage < 0 || math.IsNaN(damage) || math.IsInf(damage, 0) {
		return fmt.Errorf("invalid native unit damage")
	}
	current, err := CurrentUnitHealth(*target)
	if err != nil {
		return err
	}
	if runtime == nil {
		return ErrNativeUnitHealthUnavailable
	}
	definition, known := runtime.Unit(target.TypeID)
	if !known || definition.NativeHealth == nil {
		return ErrNativeUnitHealthUnavailable
	}
	special := definition.NativeHealth.SpecialForces
	if !special {
		professional, err := sourceUnitProfessionalValue(*target)
		if err != nil {
			return err
		}
		special = professional
	}
	if !special {
		modifier, err := SourceReadinessHPModifier(state, target.OwnerID)
		if err != nil {
			return err
		}
		damage *= 1 / modifier
		if math.IsNaN(damage) || math.IsInf(damage, 0) {
			return fmt.Errorf("native readiness-adjusted damage overflow")
		}
	}
	return SetNativeUnitHealth(target, max(0, current-damage))
}
func NativeUnitMaximumHealth(state State, id string) (float64, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return 0, err
	}
	unit, known := unitByID(state, id)
	if !known {
		return 0, ErrNativeUnitHealthUnavailable
	}
	return nativeUnitMaximumHealth(state, *unit, runtime)
}

func sourceUnitProfessionalValue(unit Unit) (bool, error) {
	if !validNativeUnitHealth(unit.NativeHealth) || unit.NativeHealth.Professional == nil || unit.IsProfessional != *unit.NativeHealth.Professional {
		return false, ErrNativeUnitHealthUnavailable
	}
	return *unit.NativeHealth.Professional, nil
}

// SourceUnitProfessional reads the live source flag. Neither a nil old flag nor
// the compatibility IsProfessional value establishes known false/true history.
func SourceUnitProfessional(state State, id string) (bool, error) {
	if state.NativeSourcePreflight {
		return false, ErrNativeUnitHealthUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	if runtime == nil || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion {
		return false, ErrNativeUnitHealthUnavailable
	}
	unit, known := unitByID(state, id)
	if !known {
		return false, ErrNativeUnitHealthUnavailable
	}
	return sourceUnitProfessionalValue(*unit)
}

// MarkNativeUnitProfessional is UnitData::SetIsProfessional(TRUE)'s actual
// callback primitive. The only source callers (gameinit_SpewUnits) pass TRUE;
// the original ignores its BOOL parameter and provides no clear callback.
// It does not retroactively recalculate retained readiness material cost.
func MarkNativeUnitProfessional(ctx context.Context, state *State, id string) error {
	if ctx == nil {
		return fmt.Errorf("native professional callback requires request context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state == nil || state.NativeSourcePreflight {
		return ErrNativeUnitHealthUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion {
		return ErrNativeUnitHealthUnavailable
	}
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrNativeUnitHealthUnavailable
	}
	unit, known := unitByID(*state, id)
	if !known || !validNativeUnitHealth(unit.NativeHealth) {
		return ErrNativeUnitHealthUnavailable
	}
	next := cloneNativeUnitHealth(unit.NativeHealth)
	professional := true
	next.Professional = &professional
	if err := ctx.Err(); err != nil {
		return err
	}
	unit.NativeHealth = next
	unit.IsProfessional = true
	return nil
}
