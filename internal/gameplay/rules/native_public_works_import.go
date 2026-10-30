package rules

import (
	"fmt"
	"strconv"
)

func nativePublicWorksInteger(field RetailRawField) (int, error) {
	if len(field.Values) != 1 || len(field.Fields) != 0 {
		return 0, fmt.Errorf("%s requires one source integer", field.Key)
	}
	value, err := strconv.ParseInt(field.Values[0], 10, 32)
	return int(value), err
}
func nativePublicWorksString(field RetailRawField) (string, error) {
	if len(field.Values) != 1 || len(field.Fields) != 0 || field.Values[0] == "" {
		return "", fmt.Errorf("%s requires one source identity", field.Key)
	}
	return field.Values[0], nil
}
func nativePublicWorksClass(field RetailRawField) (uint32, error) {
	if len(field.Values) == 0 || len(field.Fields) != 0 {
		return 0, fmt.Errorf("missing native class")
	}
	var out uint32
	for _, name := range field.Values {
		bit, ok := nativePublicWorksClasses[name]
		if !ok {
			return 0, fmt.Errorf("unknown native class %q", name)
		}
		out |= bit
	}
	return out, nil
}
func importNativePublicWorksRecord(record RetailRawRecord) (NativePublicWorksRecord, error) {
	out := NativePublicWorksRecord{ID: record.ID, CantBuildOn: []string{}, CanSee: []string{}, Flags: []string{}, Effects: []NativePublicWorksEffect{}}
	if record.Kind != "terrain_improvement" {
		return out, fmt.Errorf("wrong source record kind")
	}
	seen := map[string]bool{}
	for _, field := range record.Fields {
		var err error
		switch field.Key {
		case "Class", "Excludes":
			var value uint32
			value, err = nativePublicWorksClass(field)
			if field.Key == "Class" {
				out.Class |= value
			} else {
				out.Excludes |= value
			}
		case "TerrainEffect", "Effect":
			var value NativePublicWorksEffect
			value, err = importNativePublicWorksEffect(field.Fields)
			if len(field.Values) != 0 {
				err = fmt.Errorf("effect cannot have scalar values")
			}
			if field.Key == "TerrainEffect" {
				out.Effects = append(out.Effects, value)
			} else if out.Default != nil {
				err = fmt.Errorf("duplicate default effect")
			} else {
				out.Default = &value
			}
		case "CantBuildOn":
			var value string
			value, err = nativePublicWorksString(field)
			out.CantBuildOn = append(out.CantBuildOn, value)
		case "GLHidden":
			if len(field.Values) != 0 || len(field.Fields) != 0 {
				err = fmt.Errorf("invalid source flag")
			}
			out.Flags = append(out.Flags, field.Key)
		case "CanSee":
			var value string
			value, err = nativePublicWorksString(field)
			out.CanSee = append(out.CanSee, value)
		case "IntBorderRadius", "SquaredBorderRadius":
			if seen[field.Key] {
				return out, fmt.Errorf("duplicate %s", field.Key)
			}
			seen[field.Key] = true
			var value int
			value, err = nativePublicWorksInteger(field)
			if field.Key == "IntBorderRadius" {
				out.IntBorderRadius = value
			} else {
				out.SquaredBorderRadius = value
			}
		case "Level", "TerraformTerrain":
			if seen[field.Key] {
				return out, fmt.Errorf("duplicate %s", field.Key)
			}
			seen[field.Key] = true
			if field.Key == "Level" {
				out.Level, err = nativePublicWorksInteger(field)
			} else {
				out.TerraformTerrain, err = nativePublicWorksString(field)
			}
		case "Icon", "Tooltip", "Statusbar", "Sound", "ConstructionTiles", "Column":
			// Presentation-only, retained in SourceHash but never execution authority.
			if len(field.Fields) != 0 || len(field.Values) != 1 {
				err = fmt.Errorf("invalid presentation field %s", field.Key)
			}
		default:
			return out, fmt.Errorf("unhandled native improvement field %q", field.Key)
		}
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func importNativePublicWorksEffect(fields []RetailRawField) (NativePublicWorksEffect, error) {
	out := NativePublicWorksEffect{Terrains: []string{}, Flags: []string{}, ObsoleteAdvances: []string{}}
	integers := map[string]*int{"BonusFood": &out.Food, "BonusProduction": &out.Production, "BonusGold": &out.Gold, "ProductionCost": &out.Cost, "ProductionTime": &out.Turns, "VisionRange": &out.VisionRange, "RadarRange": &out.RadarRange, "Freight": &out.Freight}
	seen := map[string]bool{}
	for _, field := range fields {
		if field.Key != "Terrain" && field.Key != "ObsoleteAdvance" && seen[field.Key] {
			return out, fmt.Errorf("duplicate effect field %s", field.Key)
		}
		seen[field.Key] = true
		var err error
		if target, ok := integers[field.Key]; ok {
			*target, err = nativePublicWorksInteger(field)
		} else {
			switch field.Key {
			case "Terrain":
				var value string
				value, err = nativePublicWorksString(field)
				out.Terrains = append(out.Terrains, value)
			case "MoveCost":
				var value int
				value, err = nativePublicWorksInteger(field)
				out.MovementCost = &value
			case "ObsoleteAdvance":
				var value string
				value, err = nativePublicWorksString(field)
				out.ObsoleteAdvances = append(out.ObsoleteAdvances, value)
			case "EnableAdvance":
				out.EnableAdvance, err = nativePublicWorksString(field)
			case "DefenseBonus", "HealRate":
				var text string
				text, err = nativePublicWorksString(field)
				if err == nil {
					var value float64
					value, err = strconv.ParseFloat(text, 64)
					if field.Key == "DefenseBonus" {
						out.DefenseBonus = value
					} else {
						out.HealRate = value
					}
				}
			case "Airport", "Radar", "ListeningPost", "CanUpgrade", "Endgame":
				if len(field.Values) != 0 || len(field.Fields) != 0 {
					err = fmt.Errorf("invalid effect flag")
				}
				out.Flags = append(out.Flags, field.Key)
			case "TilesetIndex":
				_, err = nativePublicWorksInteger(field)
			default:
				return out, fmt.Errorf("unhandled native effect field %q", field.Key)
			}
		}
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
