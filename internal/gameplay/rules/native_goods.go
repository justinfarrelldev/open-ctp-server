package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const NativeGoodsVersion = "ctp2-source-goods-v1"

type NativeGoodsRecord struct {
	ID          string `json:"id"`
	SourceIndex int    `json:"source_index"`
	Food        int32  `json:"food"`
	Production  int32  `json:"production"`
	Gold        int32  `json:"gold"`
}

// Original ResourceRecord numeric getters are unconditional, generated0 when
// absent. World good values use separate captured ConstDB bounds, not Gold.
type RuntimeNativeGoods struct {
	Version             string              `json:"version"`
	GoodsSourceHash     string              `json:"goods_source_hash"`
	ConstantsSourceHash string              `json:"constants_source_hash"`
	MinimumValue        float64             `json:"minimum_value"`
	MaximumValue        float64             `json:"maximum_value"`
	Records             []NativeGoodsRecord `json:"records"`
}

func (p *NativeGoodsRecord) UnmarshalJSON(raw []byte) error {
	var next NativeGoodsRecord
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"id": &next.ID, "source_index": &next.SourceIndex, "food": &next.Food, "production": &next.Production, "gold": &next.Gold}, "source goods record"); err != nil {
		return err
	}
	*p = next
	return nil
}
func (p *RuntimeNativeGoods) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeGoods
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "goods_source_hash": &next.GoodsSourceHash, "constants_source_hash": &next.ConstantsSourceHash, "minimum_value": &next.MinimumValue, "maximum_value": &next.MaximumValue, "records": &next.Records}, "source goods profile"); err != nil {
		return err
	}
	if err := ValidateNativeGoods(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeGoods(p *RuntimeNativeGoods) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeGoodsVersion || !validOriginalAIHash(p.GoodsSourceHash) || !validOriginalAIHash(p.ConstantsSourceHash) || p.Records == nil || len(p.Records) == 0 || len(p.Records) > 1<<16 || math.IsNaN(p.MinimumValue) || math.IsNaN(p.MaximumValue) || math.IsInf(p.MinimumValue, 0) || math.IsInf(p.MaximumValue, 0) || p.MinimumValue < 0 || p.MaximumValue < p.MinimumValue || p.MaximumValue > math.MaxInt32-1 {
		return fmt.Errorf("invalid source goods profile")
	}
	seen := map[string]bool{}
	for n, r := range p.Records {
		if !strings.HasPrefix(r.ID, "TERRAIN_") || len(r.ID) > 4096 || strings.ContainsRune(r.ID, 0) || seen[r.ID] || r.SourceIndex != n {
			return fmt.Errorf("invalid source goods ordinal/identity")
		}
		seen[r.ID] = true
	}
	return nil
}

func CompileNativeGoods(goods, constants []byte) (*RuntimeNativeGoods, error) {
	if len(goods) == 0 || len(goods) > 8<<20 || len(constants) == 0 || len(constants) > 8<<20 {
		return nil, fmt.Errorf("source goods input exceeds bound")
	}
	fields, err := lexRetailCTP2(string(goods), "goods.txt")
	if err != nil {
		return nil, err
	}
	if len(fields) > 1<<20 {
		return nil, fmt.Errorf("source goods token bound")
	}
	goodsHash := sha256.Sum256(goods)
	constHash := sha256.Sum256(constants)
	profile := &RuntimeNativeGoods{Version: NativeGoodsVersion, GoodsSourceHash: hex.EncodeToString(goodsHash[:]), ConstantsSourceHash: hex.EncodeToString(constHash[:]), Records: []NativeGoodsRecord{}}
	for at := 0; at < len(fields); {
		if at+1 >= len(fields) || fields[at+1].value != "{" {
			return nil, fmt.Errorf("source goods record expected")
		}
		row := NativeGoodsRecord{ID: fields[at].value, SourceIndex: len(profile.Records)}
		end, known := nativeActionClosing(fields, at+1)
		if !known {
			return nil, fmt.Errorf("unclosed source goods record")
		}
		seen := map[string]bool{}
		for n := at + 2; n < end; n++ {
			key := fields[n].value
			if seen[key] {
				return nil, fmt.Errorf("duplicate source goods field %s", key)
			}
			seen[key] = true
			if key == "GLHidden" {
				continue
			}
			switch key {
			case "Gold", "Food", "Production", "SpriteID", "Probability", "Sound", "Icon":
			default:
				return nil, fmt.Errorf("unsupported source goods field %s", key)
			}
			if n+1 >= end || fields[n+1].value == "{" || fields[n+1].value == ":" {
				return nil, fmt.Errorf("invalid source goods scalar")
			}
			n++
			value := fields[n].value
			switch key {
			case "Gold", "Food", "Production", "SpriteID":
				integer, err := strconv.ParseInt(value, 10, 32)
				if err != nil {
					return nil, err
				}
				switch key {
				case "Gold":
					row.Gold = int32(integer)
				case "Food":
					row.Food = int32(integer)
				case "Production":
					row.Production = int32(integer)
				}
			case "Probability":
				probability, err := strconv.ParseFloat(value, 64)
				if err != nil || math.IsNaN(probability) || math.IsInf(probability, 0) || probability < 0 {
					return nil, fmt.Errorf("invalid source goods probability")
				}
			}
		}
		profile.Records = append(profile.Records, row)
		if len(profile.Records) > 1<<16 {
			return nil, fmt.Errorf("source goods record bound")
		}
		at = end + 1
	}
	tokens, err := lexOriginalAI("Const.txt", constants)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for n, token := range tokens {
		if token.value != "MIN_GOOD_VALUE" && token.value != "MAX_GOOD_VALUE" {
			continue
		}
		if seen[token.value] || n+1 >= len(tokens) || tokens[n+1].line != token.line || n+2 < len(tokens) && tokens[n+2].line == token.line {
			return nil, fmt.Errorf("missing/ambiguous source goods value bound")
		}
		seen[token.value] = true
		value, err := strconv.ParseFloat(tokens[n+1].value, 64)
		if err != nil {
			return nil, err
		}
		if token.value == "MIN_GOOD_VALUE" {
			profile.MinimumValue = value
		} else {
			profile.MaximumValue = value
		}
	}
	if !seen["MIN_GOOD_VALUE"] || !seen["MAX_GOOD_VALUE"] {
		return nil, fmt.Errorf("source goods value bounds unavailable")
	}
	if err := ValidateNativeGoods(profile); err != nil {
		return nil, err
	}
	return profile, nil
}

func validateNativeGoodsJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen, records := false, false
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		records = records || strings.EqualFold(key, "records")
		if !strings.EqualFold(key, "native_goods") {
			continue
		}
		if seen || key != "native_goods" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous source goods profile")
		}
		seen = true
		var profile RuntimeNativeGoods
		if err := json.Unmarshal(value, &profile); err != nil {
			return err
		}
	}
	if seen && records {
		return fmt.Errorf("source goods require explicit runtime projection")
	}
	return nil
}
