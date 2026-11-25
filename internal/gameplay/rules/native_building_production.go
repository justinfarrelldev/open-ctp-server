package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

const NativeBuildingProductionVersion = "ctp2-source-building-production-v1"

// Complete selected Feat DB's FindBuildingFeats result. Optional absence is
// UNKNOWN; an explicitly compiled empty catalog is a known empty slice. These
// static rules do not authorize handlers, world mutations, work or commands.
type RuntimeNativeBuildingProduction struct {
	Version          string   `json:"version"`
	FeatSourceSHA256 string   `json:"feat_source_sha256"`
	FeatBuildingIDs  []string `json:"feat_building_ids"`
}

func (p *RuntimeNativeBuildingProduction) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeBuildingProduction
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "feat_source_sha256": &next.FeatSourceSHA256, "feat_building_ids": &next.FeatBuildingIDs}, "source building production"); err != nil {
		return err
	}
	if err := ValidateNativeBuildingProduction(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

func ValidateNativeBuildingProduction(p *RuntimeNativeBuildingProduction) error {
	if p == nil || p.Version != NativeBuildingProductionVersion || p.FeatBuildingIDs == nil {
		return fmt.Errorf("source building feat closure unavailable")
	}
	digest, err := hex.DecodeString(p.FeatSourceSHA256)
	if err != nil || len(digest) != sha256.Size || strings.ToLower(p.FeatSourceSHA256) != p.FeatSourceSHA256 {
		return fmt.Errorf("source building feat digest invalid")
	}
	for i, id := range p.FeatBuildingIDs {
		if !strings.HasPrefix(id, "IMPROVE_") || len(id) <= len("IMPROVE_") || (i > 0 && p.FeatBuildingIDs[i-1] >= id) {
			return fmt.Errorf("source building feat binding invalid")
		}
		for _, ch := range id {
			if ch != '_' && !(ch >= 'A' && ch <= 'Z') && !(ch >= '0' && ch <= '9') {
				return fmt.Errorf("source building feat binding invalid")
			}
		}
	}
	return nil
}

func CompileNativeBuildingProduction(featSource []byte) (*RuntimeNativeBuildingProduction, error) {
	var rows []RetailRawRecord
	if strings.TrimSpace(string(featSource)) != "0" {
		var err error
		rows, err = ParseRetailRawRecords("feat.txt", featSource, RetailCatalog{Kind: "feat", Prefixes: []string{"FEAT_"}})
		if err != nil {
			return nil, err
		}
	}
	ids := map[string]bool{}
	for _, row := range rows {
		blocks := 0
		for _, field := range row.Fields {
			if field.Key == "Building" {
				blocks++
				if len(field.Fields) == 0 || len(field.Values) != 0 {
					return nil, fmt.Errorf("malformed source building feat block")
				}
			}
		}
		if blocks > 1 {
			return nil, fmt.Errorf("duplicate source building feat block")
		}
		if blocks == 0 {
			continue
		}
		feat, err := compileRetailFeat(row)
		if err != nil {
			return nil, err
		}
		if feat.BuildingID == "" {
			return nil, fmt.Errorf("source building feat lacks type")
		}
		ids[feat.BuildingID] = true
	}
	digest := sha256.Sum256(featSource)
	p := &RuntimeNativeBuildingProduction{Version: NativeBuildingProductionVersion, FeatSourceSHA256: hex.EncodeToString(digest[:]), FeatBuildingIDs: make([]string, 0, len(ids))}
	for id := range ids {
		p.FeatBuildingIDs = append(p.FeatBuildingIDs, id)
	}
	sort.Strings(p.FeatBuildingIDs)
	return p, ValidateNativeBuildingProduction(p)
}
