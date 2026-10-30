package rules

import (
	"fmt"
	"strings"
)

const OriginalNativeConnectivityVersion = "ctp2-2003-native-connectivity-v1"
const maxNativeConnectivityRecords = 1 << 20

type NativeConnectivityTerrain struct {
	ID       string             `json:"id"`
	Movement NativeMovementMask `json:"movement"`
}
type NativeConnectivityImprovement struct {
	ID          string `json:"id"`
	AddsLand    bool   `json:"adds_land"`
	CanalTunnel bool   `json:"canal_tunnel"`
}
type RuntimeNativeConnectivity struct {
	Version      string                          `json:"version"`
	Terrains     []NativeConnectivityTerrain     `json:"terrains"`
	Improvements []NativeConnectivityImprovement `json:"improvements"`
}

// NativeConnectivityCell describes current public environment facts, never a
// canonical continent identity/size. City port membership is derived separately.
type NativeConnectivityCell struct {
	Version     string             `json:"version"`
	Movement    NativeMovementMask `json:"movement"`
	CanalTunnel bool               `json:"canal_tunnel"`
}
type PreparedNativeConnectivity struct {
	terrains     map[string]NativeMovementMask
	improvements map[string]NativeConnectivityImprovement
}

func PrepareNativeConnectivity(p *RuntimeNativeConnectivity) (*PreparedNativeConnectivity, error) {
	if p == nil {
		return nil, nil
	}
	if p.Version != OriginalNativeConnectivityVersion || len(p.Terrains) == 0 || len(p.Terrains) > maxNativeConnectivityRecords || len(p.Improvements) > maxNativeConnectivityRecords-len(p.Terrains) {
		return nil, fmt.Errorf("unsupported/incomplete native connectivity profile")
	}
	out := &PreparedNativeConnectivity{terrains: make(map[string]NativeMovementMask, len(p.Terrains)), improvements: make(map[string]NativeConnectivityImprovement, len(p.Improvements))}
	for _, t := range p.Terrains {
		if strings.TrimSpace(t.ID) == "" || t.Movement&^allNativeMovement != 0 {
			return nil, fmt.Errorf("invalid native connectivity terrain")
		}
		if _, ok := out.terrains[t.ID]; ok {
			return nil, fmt.Errorf("duplicate native connectivity terrain")
		}
		out.terrains[t.ID] = t.Movement
	}
	for _, i := range p.Improvements {
		if strings.TrimSpace(i.ID) == "" || i.CanalTunnel && !i.AddsLand {
			return nil, fmt.Errorf("invalid native connectivity improvement")
		}
		if _, ok := out.improvements[i.ID]; ok {
			return nil, fmt.Errorf("duplicate native connectivity improvement")
		}
		out.improvements[i.ID] = i
	}
	return out, nil
}
func ValidateNativeConnectivity(r RuntimeRules) error {
	p, err := PrepareNativeConnectivity(r.NativeConnectivity)
	if err != nil || p == nil {
		return err
	}
	if len(p.terrains) != len(r.Movement.Terrains) || len(p.improvements) != len(r.TerrainImprovements) {
		return fmt.Errorf("native connectivity catalog closure mismatch")
	}
	seen := make(map[string]bool)
	for _, t := range r.Movement.Terrains {
		if _, ok := p.terrains[t.ID]; !ok || seen[t.ID] {
			return fmt.Errorf("native connectivity missing/duplicate terrain reference")
		}
		seen[t.ID] = true
	}
	seen = make(map[string]bool)
	for _, i := range r.TerrainImprovements {
		if _, ok := p.improvements[i.ID]; !ok || seen[i.ID] {
			return fmt.Errorf("native connectivity missing/duplicate improvement reference")
		}
		seen[i.ID] = true
	}
	return nil
}
func CloneNativeConnectivity(p *RuntimeNativeConnectivity) *RuntimeNativeConnectivity {
	if p == nil {
		return nil
	}
	out := *p
	out.Terrains = append([]NativeConnectivityTerrain(nil), p.Terrains...)
	out.Improvements = append(make([]NativeConnectivityImprovement, 0, len(p.Improvements)), p.Improvements...)
	return &out
}

// Cell implements Cell::CalcMovementType and InsertDBImprovement over COMPLETE
// current completed improvement identities. Unknown records cannot mean absent.
func (p *PreparedNativeConnectivity) Cell(terrain string, improvements []string) (NativeConnectivityCell, bool) {
	if p == nil || len(improvements) > maxNativeConnectivityRecords {
		return NativeConnectivityCell{}, false
	}
	movement, ok := p.terrains[terrain]
	if !ok {
		return NativeConnectivityCell{}, false
	}
	out := NativeConnectivityCell{Version: OriginalNativeConnectivityVersion, Movement: movement}
	for _, id := range improvements {
		i, ok := p.improvements[id]
		if !ok {
			return NativeConnectivityCell{}, false
		}
		if i.AddsLand {
			out.Movement |= NativeMoveLand
		}
		out.CanalTunnel = out.CanalTunnel || i.CanalTunnel
	}
	return out, true
}
func projectNativeConnectivity(db RetailRules) *RuntimeNativeConnectivity {
	if len(db.Terrains) == 0 {
		return nil
	}
	p := &RuntimeNativeConnectivity{Version: OriginalNativeConnectivityVersion, Terrains: []NativeConnectivityTerrain{}, Improvements: []NativeConnectivityImprovement{}}
	for _, t := range db.Terrains {
		record := NativeConnectivityTerrain{ID: t.ID}
		for _, bit := range t.MovementTypes {
			switch strings.ToLower(bit) {
			case "land":
				record.Movement |= NativeMoveLand
			case "sea":
				record.Movement |= NativeMoveSea
			case "air":
				record.Movement |= NativeMoveAir
			case "mountain":
				record.Movement |= NativeMoveMountain
			case "trade":
				record.Movement |= NativeMoveTrade
			case "shallowwater":
				record.Movement |= NativeMoveShallowWater
			case "space":
				record.Movement |= NativeMoveSpace
			default:
				return nil
			}
		}
		p.Terrains = append(p.Terrains, record)
	}
	for _, i := range db.TerrainImprovements {
		record := NativeConnectivityImprovement{ID: i.ID}
		classes := []string{}
		for _, field := range i.RawFields {
			if strings.EqualFold(field.Key, "Class") {
				classes = append(classes, field.Values...)
			}
		}
		if len(classes) == 0 {
			classes = []string{i.Class}
		}
		for _, class := range classes {
			switch strings.ToLower(class) {
			case "oceanroad":
				record.CanalTunnel = true
				record.AddsLand = true
			case "road":
				record.AddsLand = record.AddsLand || (i.Level > 0 && i.Level < 4)
			case "farm", "mine", "atm", "oceanfarm", "oceanmine", "oceanatm", "structure1", "structure2", "landdetector", "oceandetector", "terraform", "":
			default:
				return nil
			}
		}
		p.Improvements = append(p.Improvements, record)
	}
	return p
}
