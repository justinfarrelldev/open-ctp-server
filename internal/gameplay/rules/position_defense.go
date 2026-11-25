package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const PositionDefenseVersion = "ctp2-corrected-position-defense-v1"

type RuntimePositionDefense struct {
	Version           string  `json:"version"`
	SourceSHA256      string  `json:"source_sha256"`
	EntrenchmentBonus float64 `json:"entrenchment_bonus"`
}

func (p *RuntimePositionDefense) UnmarshalJSON(raw []byte) error {
	var next RuntimePositionDefense
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "entrenchment_bonus": &next.EntrenchmentBonus}, "position defense"); err != nil {
		return err
	}
	if err := ValidatePositionDefense(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func clonePositionDefense(p *RuntimePositionDefense) *RuntimePositionDefense {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}
func ValidatePositionDefense(p *RuntimePositionDefense) error {
	if p != nil && (p.Version != PositionDefenseVersion || !validOriginalAIHash(p.SourceSHA256) || math.IsNaN(p.EntrenchmentBonus) || math.IsInf(p.EntrenchmentBonus, 0)) {
		return fmt.Errorf("invalid source position defense profile")
	}
	return nil
}
func CompilePositionDefense(raw []byte) (*RuntimePositionDefense, error) {
	if len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("position defense source exceeds bound")
	}
	var value float64
	seen := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.SplitN(line, "#", 2)[0]
		line = strings.SplitN(line, "//", 2)[0]
		f := strings.Fields(line)
		if len(f) == 0 || !strings.EqualFold(f[0], "ENTRENCHMENT_BONUS") {
			continue
		}
		if seen || f[0] != "ENTRENCHMENT_BONUS" || len(f) != 2 {
			return nil, fmt.Errorf("ambiguous source entrenchment coefficient")
		}
		seen = true
		v, err := strconv.ParseFloat(f[1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("nonfinite source entrenchment coefficient")
		}
		value = v
	}
	if !seen {
		return nil, nil
	}
	sum := sha256.Sum256(raw)
	return &RuntimePositionDefense{Version: PositionDefenseVersion, SourceSHA256: hex.EncodeToString(sum[:]), EntrenchmentBonus: value}, nil
}

// Base is Cell::GetTerrainDefenseBonus's EnvBase double, NOT the river bonus.
type RuntimeTerrainDefense struct {
	Version string  `json:"version"`
	Base    float64 `json:"base"`
}

func (p *RuntimeTerrainDefense) UnmarshalJSON(raw []byte) error {
	var next RuntimeTerrainDefense
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "base": &next.Base}, "terrain defense"); err != nil {
		return err
	}
	if err := validateTerrainDefense(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateTerrainDefense(p *RuntimeTerrainDefense) error {
	if p != nil && (p.Version != PositionDefenseVersion || math.IsNaN(p.Base) || math.IsInf(p.Base, 0)) {
		return fmt.Errorf("invalid raw terrain defense profile")
	}
	return nil
}

type PositionDefenseInput struct {
	BaseDefense      float64
	DefenderMovement NativeMovementMask
	Surface          NativeMovementMask
	CityBonus        float64
	Entrenched       bool
	TerrainBonus     float64
	FortBonuses      []float64
}

// Corrected CTP-COMBAT-011: a common positive guard surrounds the WHOLE source
// land/mountain/sea/space disjunction. Air/shallow-only are not invented clauses.
// Surface is a CURRENT retained Cell::m_env read, never rebuilt from terrain ID.
func CorrectedPositionDefense(p *RuntimePositionDefense, in PositionDefenseInput) (float64, error) {
	if p == nil {
		return 0, fmt.Errorf("position defense unavailable")
	}
	if err := ValidatePositionDefense(p); err != nil {
		return 0, err
	}
	if in.DefenderMovement&^allNativeMovement != 0 || in.Surface&^allNativeMovement != 0 || len(in.FortBonuses) > 1<<20 {
		return 0, fmt.Errorf("position defense movement/fort scope invalid")
	}
	for _, v := range []float64{in.BaseDefense, in.CityBonus, in.TerrainBonus} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("position defense input is nonfinite")
		}
	}
	if in.BaseDefense < 0 {
		return 0, fmt.Errorf("negative source base defense")
	}
	if in.Surface&(NativeMoveSea|NativeMoveShallowWater) != 0 && in.DefenderMovement&(NativeMoveSea|NativeMoveShallowWater) == 0 {
		return 1, nil
	}
	defense := in.BaseDefense + in.CityBonus
	if in.Entrenched {
		defense += in.BaseDefense * p.EntrenchmentBonus
	}
	fort := 0.0
	for _, value := range in.FortBonuses {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, fmt.Errorf("nonfinite current fort bonus")
		}
		fort += value
		if math.IsInf(fort, 0) {
			return 0, fmt.Errorf("fort sum is nonfinite")
		}
	}
	defense += in.BaseDefense * fort
	matches := in.DefenderMovement&in.Surface&(NativeMoveLand|NativeMoveMountain|NativeMoveSpace) != 0 || in.DefenderMovement&NativeMoveSea != 0 && in.Surface&(NativeMoveSea|NativeMoveShallowWater) != 0
	if in.TerrainBonus > 0 && matches {
		defense += in.BaseDefense * in.TerrainBonus
	}
	if math.IsNaN(defense) || math.IsInf(defense, 0) {
		return 0, fmt.Errorf("position defense result is nonfinite")
	}
	return defense, nil
}
