package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const NativeVictorySlaveryVersion = "ctp2-source-victory-slave-capacity-v1"
const NativeVictorySlaveProjectedDistanceVersion = "ctp2-source-rect-projected-slave-city-distance-v1"

// Optional source fact, not an execution capability. Nil is unknown; zero is a
// real constant which deliberately disables the guarded-capacity first pass.
// The source's unrestricted nearest-city fallback still applies at zero.
type NativeVictorySlavery struct {
	Version           string `json:"version"`
	SourceSHA256      string `json:"source_sha256"`
	SlavesPerMilitary int32  `json:"slaves_per_military"`
	// Empty retains only the constant; importing Const.txt cannot certify a
	// native coordinate mapping or activate a distance adapter.
	DistanceVersion string `json:"distance_version"`
}

func (p *NativeVictorySlavery) UnmarshalJSON(raw []byte) error {
	var next NativeVictorySlavery
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "slaves_per_military": &next.SlavesPerMilitary, "distance_version": &next.DistanceVersion}, "victory slave capacity"); err != nil {
		return err
	}
	if err := ValidateNativeVictorySlavery(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

func ValidateNativeVictorySlavery(p *NativeVictorySlavery) error {
	if p != nil && (p.Version != NativeVictorySlaveryVersion || !validOriginalAIHash(p.SourceSHA256) || p.SlavesPerMilitary < 0 || p.DistanceVersion != "" && p.DistanceVersion != NativeVictorySlaveProjectedDistanceVersion) {
		return fmt.Errorf("invalid source victory slave capacity")
	}
	return nil
}

// CompileNativeVictorySlavery retains the actual signed32 ConstDB value. It
// never substitutes retail's three for a missing constant or a declared zero.
func CompileNativeVictorySlavery(raw []byte) (*NativeVictorySlavery, error) {
	if len(raw) > 4<<20 {
		return nil, fmt.Errorf("victory slave capacity source exceeds bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	const key = "SLAVES_PER_MILITARY_UNIT"
	var p *NativeVictorySlavery
	for n, token := range tokens {
		if !strings.EqualFold(token.value, key) {
			continue
		}
		if token.value != key || p != nil || n+1 >= len(tokens) || tokens[n+1].line != token.line {
			return nil, fmt.Errorf("missing/ambiguous source victory slave capacity")
		}
		// The shared lexer strips quotes. Do not certify a constant from a
		// quoted name/value or a word embedded in another source declaration.
		// Only the supported literal two-field line (plus # comment) is known.
		start := 0
		for line := 1; line < token.line; line++ {
			next := bytes.IndexByte(raw[start:], '\n')
			if next < 0 {
				return nil, fmt.Errorf("invalid victory slave capacity source line")
			}
			start += next + 1
		}
		end := bytes.IndexByte(raw[start:], '\n')
		if end < 0 {
			end = len(raw) - start
		}
		fields := strings.Fields(strings.SplitN(string(raw[start:start+end]), "#", 2)[0])
		if len(fields) != 2 || fields[0] != key || fields[1] != tokens[n+1].value {
			return nil, fmt.Errorf("ambiguous victory slave capacity literal")
		}
		value, err := strconv.ParseInt(tokens[n+1].value, 10, 32)
		if err != nil || value < 0 {
			return nil, fmt.Errorf("invalid source victory slave capacity value")
		}
		hash := sha256.Sum256(raw)
		p = &NativeVictorySlavery{Version: NativeVictorySlaveryVersion, SourceSHA256: hex.EncodeToString(hash[:]), SlavesPerMilitary: int32(value)}
	}
	return p, nil
}
