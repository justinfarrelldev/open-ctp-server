package rules

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var originalAIReferenceSources = []struct{ name, kind, prefix string }{
	{"Units.txt", "Unit", "UNIT_"}, {"buildings.txt", "Building", "IMPROVE_"},
	{"Wonder.txt", "Wonder", "WONDER_"}, {"Advance.txt", "Advance", "ADVANCE_"},
	{"tileimp.txt", "TerrainImprovement", "TILEIMP_"}, {"govern.txt", "Government", "GOVERNMENT_"},
	{"Orders.txt", "Order", "ORDER_"},
}

// CompileOriginalAIReferences reads only record identities/framing from the
// seven static game catalogs referenced by AI schemas. It does not certify their
// gameplay values or import partial AI strategy values from a sibling directory.
func CompileOriginalAIReferences(files map[string][]byte) ([]OriginalAIReference, error) {
	if len(files) != len(originalAIReferenceSources) {
		return nil, fmt.Errorf("original AI references require exactly %d game catalogs", len(originalAIReferenceSources))
	}
	var refs []OriginalAIReference
	for _, source := range originalAIReferenceSources {
		data, ok := files[source.name]
		if !ok {
			return nil, fmt.Errorf("missing game reference catalog %s", source.name)
		}
		tokens, err := lexOriginalAI(source.name, data)
		if err != nil {
			return nil, err
		}
		p := aiTokenParser{file: source.name, tokens: tokens}
		expected, err := p.recordCount()
		if err != nil {
			return nil, err
		}
		ref := OriginalAIReference{Kind: source.kind}
		for !p.done() {
			id, err := p.identifier()
			if err != nil {
				return nil, err
			}
			if !strings.HasPrefix(strings.ToUpper(id), source.prefix) {
				return nil, p.errorf("record %q is not a %s reference", id, source.kind)
			}
			if err := p.expect("{"); err != nil {
				return nil, err
			}
			depth := 1
			for depth > 0 && !p.done() {
				token := p.take()
				if token.quoted {
					continue
				}
				switch token.value {
				case "{":
					depth++
					if depth > 256 {
						return nil, p.errorf("game reference nesting exceeds limit")
					}
				case "}":
					depth--
				}
			}
			if depth != 0 {
				return nil, p.errorf("unterminated game reference record %q", id)
			}
			ref.IDs = append(ref.IDs, id)
		}
		if len(ref.IDs) == 0 || expected >= 0 && expected != len(ref.IDs) {
			return nil, p.errorf("game reference catalog has empty/mismatched record count")
		}
		refs = append(refs, ref)
	}
	return normalizeOriginalAIReferences(refs)
}

func (p *aiTokenParser) recordCount() (int, error) {
	if p.done() || p.tokens[p.position].quoted || !validOriginalAINumber(p.peek(), false) {
		return -1, nil
	}
	n, err := strconv.ParseInt(p.peek(), 10, 32)
	if err != nil {
		return -1, nil
	}
	if n < 0 {
		return -1, p.errorf("negative record count")
	}
	header := p.take()
	if !p.done() && p.tokens[p.position].line == header.line {
		return -1, p.errorf("record count must occupy its own line")
	}
	return int(n), nil
}

func readOriginalAIFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading original AI input %s: %w", path, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, originalAIFileLimit+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(data) > originalAIFileLimit {
		return nil, fmt.Errorf("original AI input %s exceeds size limit", path)
	}
	return data, nil
}

// LoadOriginalAIReferences is a read-only, explicitly selected names-only game
// catalog adapter for offline import tooling. No live game or session is read.
func LoadOriginalAIReferences(directory string) ([]OriginalAIReference, error) {
	if strings.TrimSpace(directory) == "" {
		return nil, fmt.Errorf("game reference directory must be explicit")
	}
	files := make(map[string][]byte, len(originalAIReferenceSources))
	for _, source := range originalAIReferenceSources {
		data, err := readOriginalAIFile(filepath.Join(directory, source.name))
		if err != nil {
			return nil, err
		}
		files[source.name] = data
	}
	return CompileOriginalAIReferences(files)
}
