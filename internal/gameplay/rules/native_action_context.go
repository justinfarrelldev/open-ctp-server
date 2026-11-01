package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const OriginalNativeActionContextVersion = "ctp2-2003-native-action-context-v1"

type RuntimeNativeBuildingActions struct {
	ID          string             `json:"id"`
	SourceIndex int                `json:"source_index"`
	Fields      map[string]float64 `json:"fields"`
	Unavailable []string           `json:"unavailable,omitempty"`
}
type RuntimeNativeActionContext struct {
	Version              string                         `json:"version"`
	ConstSourceSHA256    string                         `json:"const_source_sha256"`
	BuildingSourceSHA256 string                         `json:"building_source_sha256"`
	Floats               map[string]float64             `json:"floats"`
	Ints                 map[string]int32               `json:"ints"`
	Unavailable          []string                       `json:"unavailable,omitempty"`
	Buildings            []RuntimeNativeBuildingActions `json:"buildings"`
}

var nativeActionFloatConstants = map[string]bool{"WATCHFUL_CITY_SUCCESS_MODIFIER": true, "WATCHFUL_CITY_DEATH_MODIFIER": true, "ELITE_SPY_BONUS": true, "NON_SPACE_FUEL_COST": true, "SPECIAL_ACTION_MOVE_COST": true}
var nativeActionIntConstants = map[string]bool{"WATCHFUL_CITY_TURNS": true}
var nativeActionBuildingFields = map[string]bool{"PreventConversion": true, "PreventSlavery": true, "ProtectFromBioAgents": true, "ProtectFromNanoVirus": true}

// Raw buildingutil getters use these declared doubles directly. In particular
// native conversion divides the RAW theology sum by100 (selected .5=>.5%), not
// legacy percentPoints/independent chance rolls or a guessed balance rescale.
func CompileOriginalNativeActionContext(constData, buildingData []byte) (*RuntimeNativeActionContext, error) {
	if len(constData) == 0 || len(buildingData) == 0 || len(constData) > maxNativeUnitActionSourceBytes || len(buildingData) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native action context source exceeds bound")
	}
	constTokens, err := lexRetailCTP2(string(constData), "Const.txt")
	if err != nil {
		return nil, err
	}
	buildingTokens, err := lexRetailCTP2(string(buildingData), "buildings.txt")
	if err != nil {
		return nil, err
	}
	if len(constTokens)+len(buildingTokens) > 1<<20 {
		return nil, fmt.Errorf("native action context source token bound")
	}
	constHash := sha256.Sum256(constData)
	buildingHash := sha256.Sum256(buildingData)
	out := &RuntimeNativeActionContext{Version: OriginalNativeActionContextVersion, ConstSourceSHA256: hex.EncodeToString(constHash[:]), BuildingSourceSHA256: hex.EncodeToString(buildingHash[:]), Floats: map[string]float64{}, Ints: map[string]int32{}, Buildings: []RuntimeNativeBuildingActions{}}
	seen := map[string]bool{}
	for i := 0; i < len(constTokens); i++ {
		name := constTokens[i].value
		if !nativeActionFloatConstants[name] && !nativeActionIntConstants[name] {
			continue
		}
		if seen[name] {
			delete(out.Floats, name)
			delete(out.Ints, name)
			if !containsActionField(out.Unavailable, name) {
				out.Unavailable = append(out.Unavailable, name)
			}
			continue
		}
		seen[name] = true
		if i+1 >= len(constTokens) {
			out.Unavailable = append(out.Unavailable, name)
			continue
		}
		if nativeActionIntConstants[name] {
			value, err := strconv.ParseInt(constTokens[i+1].value, 10, 32)
			if err != nil {
				out.Unavailable = append(out.Unavailable, name)
			} else {
				out.Ints[name] = int32(value)
			}
		} else {
			value, err := strconv.ParseFloat(constTokens[i+1].value, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				out.Unavailable = append(out.Unavailable, name)
			} else {
				out.Floats[name] = value
			}
		}
		i++
	}
	ids := map[string]bool{}
	for at := 0; at < len(buildingTokens); {
		if at+1 >= len(buildingTokens) || buildingTokens[at+1].value != "{" {
			at++
			continue
		}
		id := buildingTokens[at].value
		if !strings.HasPrefix(id, "CITY_") || ids[id] {
			return nil, fmt.Errorf("invalid/duplicate native building context source record")
		}
		ids[id] = true
		end, known := nativeActionClosing(buildingTokens, at+1)
		if !known {
			return nil, fmt.Errorf("unclosed native building context source record")
		}
		building := RuntimeNativeBuildingActions{ID: id, SourceIndex: len(out.Buildings), Fields: map[string]float64{}}
		seenFields := map[string]bool{}
		for i := at + 2; i < end; i++ {
			name := buildingTokens[i].value
			if name == "{" {
				close, known := nativeActionClosing(buildingTokens, i)
				if !known {
					return nil, fmt.Errorf("unclosed nested building source block")
				}
				i = close
				continue
			}
			if !nativeActionBuildingFields[name] {
				continue
			}
			if seenFields[name] {
				delete(building.Fields, name)
				if !containsActionField(building.Unavailable, name) {
					building.Unavailable = append(building.Unavailable, name)
				}
				continue
			}
			seenFields[name] = true
			if i+1 >= end {
				building.Unavailable = append(building.Unavailable, name)
				continue
			}
			value, err := strconv.ParseFloat(buildingTokens[i+1].value, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				building.Unavailable = append(building.Unavailable, name)
			} else {
				building.Fields[name] = value
			}
			i++
		}
		out.Buildings = append(out.Buildings, building)
		if len(out.Buildings) > 1<<16 {
			return nil, fmt.Errorf("native building context source bound")
		}
		at = end + 1
	}
	if len(out.Buildings) == 0 {
		return nil, fmt.Errorf("native building context has no actual source records")
	}
	if err := ValidateRuntimeNativeActionContext(out); err != nil {
		return nil, err
	}
	return out, nil
}
func containsActionField(fields []string, want string) bool {
	for _, field := range fields {
		if field == want {
			return true
		}
	}
	return false
}
func ValidateRuntimeNativeActionContext(p *RuntimeNativeActionContext) error {
	if p == nil {
		return nil
	}
	if p.Version != OriginalNativeActionContextVersion || !validOriginalOrderHash(p.ConstSourceSHA256) || !validOriginalOrderHash(p.BuildingSourceSHA256) || len(p.Floats) > len(nativeActionFloatConstants) || len(p.Ints) > len(nativeActionIntConstants) || len(p.Unavailable) > len(nativeActionFloatConstants)+len(nativeActionIntConstants) || len(p.Buildings) > 1<<16 {
		return fmt.Errorf("invalid native action context source/version/bounds")
	}
	for name, value := range p.Floats {
		if !nativeActionFloatConstants[name] || math.IsNaN(value) || math.IsInf(value, 0) || containsActionField(p.Unavailable, name) {
			return fmt.Errorf("unsafe/unknown native action constant")
		}
		if name == "NON_SPACE_FUEL_COST" && (value < 0 || value > math.MaxInt32) {
			return fmt.Errorf("unsafe native fuel units")
		}
	}
	for name := range p.Ints {
		if !nativeActionIntConstants[name] || containsActionField(p.Unavailable, name) {
			return fmt.Errorf("unknown native integer constant")
		}
	}
	seen := map[string]bool{}
	for _, name := range p.Unavailable {
		if seen[name] || !nativeActionFloatConstants[name] && !nativeActionIntConstants[name] {
			return fmt.Errorf("ambiguous native unavailable constant")
		}
		seen[name] = true
	}
	ids := map[string]bool{}
	for i, b := range p.Buildings {
		if b.ID == "" || ids[b.ID] || b.SourceIndex != i || len(b.Fields) > len(nativeActionBuildingFields) || len(b.Unavailable) > len(nativeActionBuildingFields) {
			return fmt.Errorf("invalid native building source identity")
		}
		ids[b.ID] = true
		for name, value := range b.Fields {
			if !nativeActionBuildingFields[name] || math.IsNaN(value) || math.IsInf(value, 0) || containsActionField(b.Unavailable, name) {
				return fmt.Errorf("invalid native building raw protection")
			}
		}
		seen := map[string]bool{}
		for _, name := range b.Unavailable {
			if seen[name] || !nativeActionBuildingFields[name] {
				return fmt.Errorf("ambiguous native building protection")
			}
			seen[name] = true
		}
	}
	return nil
}
func (p *RuntimeNativeActionContext) Float(name string) (float64, bool) {
	if p == nil || p.Version != OriginalNativeActionContextVersion {
		return 0, false
	}
	value, known := p.Floats[name]
	return value, known
}
func (p *RuntimeNativeActionContext) BuildingValue(id, name string) (float64, bool) {
	if p == nil || p.Version != OriginalNativeActionContextVersion || !nativeActionBuildingFields[name] {
		return 0, false
	}
	for _, b := range p.Buildings {
		if b.ID == id {
			if containsActionField(b.Unavailable, name) {
				return 0, false
			}
			return b.Fields[name], true
		}
	}
	return 0, false
}

func (p *RuntimeNativeActionContext) Int(name string) (int32, bool) {
	if p == nil || p.Version != OriginalNativeActionContextVersion {
		return 0, false
	}
	value, known := p.Ints[name]
	return value, known
}
func validateNativeActionContextReferences(runtime RuntimeRules) error {
	p := runtime.NativeActionContext
	if err := ValidateRuntimeNativeActionContext(p); err != nil {
		return err
	}
	if p == nil {
		return nil
	}
	buildings := map[string]RuntimeProduction{}
	for _, production := range runtime.Production {
		if production.Kind == "building" {
			buildings[production.ID] = production
		}
	}
	if len(buildings) != len(p.Buildings) {
		return fmt.Errorf("native context lacks complete actual building reference table")
	}
	for _, building := range p.Buildings {
		definition, known := buildings[building.ID]
		if !known || definition.OriginalDefense == nil || definition.OriginalDefense.SourceIndex != building.SourceIndex+1 {
			return fmt.Errorf("native raw building context identity/ordinal does not close")
		}
	}
	return nil
}
