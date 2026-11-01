package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
)

const NativePublicWorksVersion = "ctp2-source-public-works-v1"

// TerrainImprovementRecord::Class bit positions from the original schema.
const (
	NativePublicWorksClassRoad      uint32 = 1 << 1
	NativePublicWorksClassOceanRoad uint32 = 1 << 7
)
const maxNativePublicWorksRecords = 16384

// RuntimeNativePublicWorks preserves source DB order, terrain-dependent effects
// and optional getter presence. It is opt-in source data, not a permission or a
// historical proof. In particular MoveCost is ABSOLUTE, not a terrain delta.
type RuntimeNativePublicWorks struct {
	Version    string                    `json:"version"`
	SourceHash string                    `json:"source_hash"`
	Records    []NativePublicWorksRecord `json:"records"`
}
type NativePublicWorksRecord struct {
	ID                  string                    `json:"id"`
	Class               uint32                    `json:"class"`
	Excludes            uint32                    `json:"excludes"`
	Level               int                       `json:"level"`
	TerraformTerrain    string                    `json:"terraform_terrain"`
	CantBuildOn         []string                  `json:"cant_build_on"`
	CanSee              []string                  `json:"can_see"`
	IntBorderRadius     int                       `json:"int_border_radius"`
	SquaredBorderRadius int                       `json:"squared_border_radius"`
	Flags               []string                  `json:"flags"`
	Effects             []NativePublicWorksEffect `json:"effects"`
	Default             *NativePublicWorksEffect  `json:"default,omitempty"`
}
type NativePublicWorksEffect struct {
	Terrains         []string `json:"terrains"`
	Food             int      `json:"food"`
	Production       int      `json:"production"`
	Gold             int      `json:"gold"`
	MovementCost     *int     `json:"movement_cost,omitempty"`
	Cost             int      `json:"cost"`
	Turns            int      `json:"turns"`
	EnableAdvance    string   `json:"enable_advance"`
	ObsoleteAdvances []string `json:"obsolete_advances"`
	DefenseBonus     float64  `json:"defense_bonus"`
	HealRate         float64  `json:"heal_rate"`
	VisionRange      int      `json:"vision_range"`
	RadarRange       int      `json:"radar_range"`
	Freight          int      `json:"freight"`
	Flags            []string `json:"flags"`
}

var nativePublicWorksClasses = map[string]uint32{
	"Farm": 1, "Road": NativePublicWorksClassRoad, "Mine": 4, "ATM": 8, "OceanFarm": 16,
	"OceanMine": 32, "OceanATM": 64, "OceanRoad": NativePublicWorksClassOceanRoad, "Structure1": 256,
	"Structure2": 512, "LandDetector": 1024, "OceanDetector": 2048, "Terraform": 4096,
}

func cloneNativePublicWorksEffect(e NativePublicWorksEffect) NativePublicWorksEffect {
	e.Terrains = append([]string{}, e.Terrains...)
	e.Flags = append([]string{}, e.Flags...)
	e.ObsoleteAdvances = append([]string{}, e.ObsoleteAdvances...)
	if e.MovementCost != nil {
		value := *e.MovementCost
		e.MovementCost = &value
	}
	return e
}

// Effect follows terrainutil_GetTerrainEffect: FIRST matching terrain block,
// otherwise generic Effect. No applicable effect is not a fabricated zero row.
func (p *RuntimeNativePublicWorks) Effect(id, terrain string) (NativePublicWorksEffect, bool) {
	if p == nil {
		return NativePublicWorksEffect{}, false
	}
	for _, record := range p.Records {
		if record.ID != id {
			continue
		}
		for _, effect := range record.Effects {
			for _, candidate := range effect.Terrains {
				if candidate == terrain {
					return cloneNativePublicWorksEffect(effect), true
				}
			}
		}
		if record.Default != nil {
			return cloneNativePublicWorksEffect(*record.Default), true
		}
		return NativePublicWorksEffect{}, false
	}
	return NativePublicWorksEffect{}, false
}

func ValidateNativePublicWorks(p *RuntimeNativePublicWorks) error {
	if p == nil {
		return nil
	}
	hash, err := hex.DecodeString(p.SourceHash)
	if p.Version != NativePublicWorksVersion || err != nil || len(hash) != sha256.Size || p.Records == nil || len(p.Records) == 0 || len(p.Records) > maxNativePublicWorksRecords {
		return fmt.Errorf("invalid native public works profile")
	}
	seen := map[string]bool{}
	total := 0
	for _, record := range p.Records {
		if record.ID == "" || seen[record.ID] || record.Class & ^uint32(8191) != 0 || record.Excludes & ^uint32(8191) != 0 || record.Level < 0 || record.Level > math.MaxInt32 || record.CantBuildOn == nil || record.CanSee == nil || record.IntBorderRadius < 0 || record.SquaredBorderRadius < 0 || record.Flags == nil || record.Effects == nil {
			return fmt.Errorf("invalid native public works record")
		}
		seen[record.ID] = true
		for _, flag := range record.Flags {
			if flag != "GLHidden" {
				return fmt.Errorf("unknown native improvement flag")
			}
		}
		for _, flag := range record.CanSee {
			if flag != "Standard" && flag != "Underwater" && flag != "Stealth" {
				return fmt.Errorf("unsupported native detection flag")
			}
		}
		effects := record.Effects
		if record.Default != nil {
			effects = append(append([]NativePublicWorksEffect{}, effects...), *record.Default)
		}
		total += len(effects)
		if total > maxNativePublicWorksRecords {
			return fmt.Errorf("native public works effects exceed bound")
		}
		for _, effect := range effects {
			if effect.Terrains == nil || effect.Flags == nil || effect.ObsoleteAdvances == nil {
				return fmt.Errorf("incomplete native public works effect")
			}
			for _, flag := range effect.Flags {
				switch flag {
				case "Airport", "Radar", "ListeningPost", "CanUpgrade", "Endgame":
				default:
					return fmt.Errorf("unknown native effect flag")
				}
			}
			values := []int{effect.Food, effect.Production, effect.Gold, effect.Cost, effect.Turns, effect.VisionRange, effect.RadarRange, effect.Freight}
			if effect.MovementCost != nil {
				values = append(values, *effect.MovementCost)
			}
			for _, v := range values {
				if int64(v) < math.MinInt32 || int64(v) > math.MaxInt32 {
					return fmt.Errorf("native public works coefficient exceeds source integer")
				}
			}
			if effect.Cost < 0 || effect.Turns < 0 || math.IsNaN(effect.DefenseBonus) || math.IsInf(effect.DefenseBonus, 0) || math.IsNaN(effect.HealRate) || math.IsInf(effect.HealRate, 0) {
				return fmt.Errorf("invalid native public works coefficient")
			}
		}
	}
	return nil
}

// ImportNativePublicWorks consumes actual raw records, never the lossy legacy
// first-effect/positiveOrOne projection. The source hash is a binding only;
// authoritative callers must supply the actual selected source catalog.
func ImportNativePublicWorks(records []RetailRawRecord) (*RuntimeNativePublicWorks, error) {
	if len(records) == 0 || len(records) > maxNativePublicWorksRecords {
		return nil, fmt.Errorf("invalid native public works source bound")
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return nil, err
	}
	if len(raw) > 8<<20 {
		return nil, fmt.Errorf("native public works source exceeds byte bound")
	}
	sum := sha256.Sum256(raw)
	p := &RuntimeNativePublicWorks{Version: NativePublicWorksVersion, SourceHash: hex.EncodeToString(sum[:]), Records: []NativePublicWorksRecord{}}
	for _, record := range records {
		out, err := importNativePublicWorksRecord(record)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", record.ID, err)
		}
		p.Records = append(p.Records, out)
	}
	if err := ValidateNativePublicWorks(p); err != nil {
		return nil, err
	}
	return p, nil
}
