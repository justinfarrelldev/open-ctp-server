package rules

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// These are schema source, not licensed game-data values. Copies and source
// digests are guarded against the supplied 2003 release by tests.
//
//go:embed data/original-ai/*.cdb
var originalAISchemaFiles embed.FS

type aiSchemaField struct {
	Name, Type, Reference string
	Repeated              bool
	Optional              bool // original Bit(...) presence mask, not value != zero
	MaxCount              int
	Members               []string
	Fields                []aiSchemaField
}
type aiRecordSchema struct {
	Name   string
	Fields []aiSchemaField
}

var originalSchemaState struct {
	once    sync.Once
	records map[string]aiRecordSchema
	hash    string
	err     error
}

func originalAISchemas() (map[string]aiRecordSchema, string, error) {
	originalSchemaState.once.Do(func() {
		records := make(map[string]aiRecordSchema)
		hash := sha256.New()
		for _, name := range []string{"goal.cdb", "strategy.cdb", "personality.cdb", "diplomacy.cdb", "dipproposal.cdb", "dipthreat.cdb"} {
			data, err := originalAISchemaFiles.ReadFile("data/original-ai/" + name)
			if err != nil {
				originalSchemaState.err = err
				return
			}
			fmt.Fprintf(hash, "%s\x00%d\x00", name, len(data))
			hash.Write(data)
			tokens, err := lexOriginalAI(name, data)
			if err != nil {
				originalSchemaState.err = err
				return
			}
			p := aiTokenParser{file: name, tokens: tokens}
			for !p.done() {
				kind, err := p.identifier()
				if err != nil {
					originalSchemaState.err = err
					return
				}
				if _, ok := records[kind]; ok {
					originalSchemaState.err = p.errorf("duplicate schema %q", kind)
					return
				}
				if err := p.expect("{"); err != nil {
					originalSchemaState.err = err
					return
				}
				fields, err := p.schemaFields(make(map[string][]aiSchemaField))
				if err != nil {
					originalSchemaState.err = err
					return
				}
				records[kind] = aiRecordSchema{Name: kind, Fields: fields}
			}
		}
		originalSchemaState.records = records
		originalSchemaState.hash = hex.EncodeToString(hash.Sum(nil))
	})
	return originalSchemaState.records, originalSchemaState.hash, originalSchemaState.err
}

type aiToken struct {
	value  string
	line   int
	quoted bool
}
type aiTokenParser struct {
	file     string
	tokens   []aiToken
	position int
}

func (p *aiTokenParser) done() bool { return p.position >= len(p.tokens) }
func (p *aiTokenParser) peek() string {
	if p.done() {
		return ""
	}
	return p.tokens[p.position].value
}
func (p *aiTokenParser) take() aiToken {
	if p.done() {
		return aiToken{line: 1}
	}
	t := p.tokens[p.position]
	p.position++
	return t
}
func (p *aiTokenParser) errorf(format string, args ...any) error {
	line := 1
	if !p.done() {
		line = p.tokens[p.position].line
	} else if len(p.tokens) > 0 {
		line = p.tokens[len(p.tokens)-1].line
	}
	return fmt.Errorf("%s:%d: %s", p.file, line, fmt.Sprintf(format, args...))
}
func (p *aiTokenParser) expect(value string) error {
	if p.done() || p.tokens[p.position].quoted || p.peek() != value {
		return p.errorf("expected %q, got %q", value, p.peek())
	}
	p.position++
	return nil
}
func (p *aiTokenParser) identifier() (string, error) {
	if p.done() || p.tokens[p.position].quoted || !validAIName(p.peek()) {
		return "", p.errorf("expected original AI identifier, got %q", p.peek())
	}
	return p.take().value, nil
}

func validAIName(value string) bool {
	if len(value) == 0 {
		return false
	}
	for i, c := range []byte(value) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && (c == '_' || c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// lexOriginalAI handles comments before token assignment and never strips them
// out of quoted values. Arity belongs to the original schema, not source lines.
func lexOriginalAI(file string, data []byte) ([]aiToken, error) {
	if len(data) > originalAIFileLimit {
		return nil, fmt.Errorf("%s: original AI file exceeds %d bytes", file, originalAIFileLimit)
	}
	text := string(data)
	line := 1
	var result []aiToken
	for i := 0; i < len(text); {
		c := text[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\v' || c == '\f' {
			i++
			continue
		}
		if c == '#' || c == '/' && i+1 < len(text) && text[i+1] == '/' {
			for i < len(text) && text[i] != '\n' {
				i++
			}
			continue
		}
		if strings.ContainsRune("{}:()[],", rune(c)) {
			result = append(result, aiToken{value: string(c), line: line})
			i++
			continue
		}
		if c == '"' {
			startLine := line
			i++
			start := i
			for i < len(text) && text[i] != '"' {
				if text[i] == '\n' {
					return nil, fmt.Errorf("%s:%d: newline in original AI quoted string", file, startLine)
				}
				i++
			}
			if i == len(text) {
				return nil, fmt.Errorf("%s:%d: unterminated quoted string", file, startLine)
			}
			result = append(result, aiToken{value: text[start:i], line: startLine, quoted: true})
			i++
			continue
		}
		start := i
		for i < len(text) {
			v := text[i]
			if v >= 'A' && v <= 'Z' || v >= 'a' && v <= 'z' || v >= '0' && v <= '9' || v == '_' || v == '.' || v == '+' || v == '-' {
				i++
				continue
			}
			break
		}
		if i == start {
			return nil, fmt.Errorf("%s:%d: invalid original AI character %q", file, line, c)
		}
		result = append(result, aiToken{value: text[start:i], line: line})
	}
	return result, nil
}

func (p *aiTokenParser) schemaFields(structs map[string][]aiSchemaField) ([]aiSchemaField, error) {
	var fields []aiSchemaField
	seen := make(map[string]bool)
	for !p.done() && p.peek() != "}" {
		word, err := p.identifier()
		if err != nil {
			return nil, err
		}
		typ := strings.ToLower(word)
		field := aiSchemaField{Type: typ}
		if typ == "bits" {
			field.Name, err = p.identifier()
			if err != nil {
				return nil, err
			}
			if err = p.expect("{"); err != nil {
				return nil, err
			}
			for !p.done() && p.peek() != "}" {
				name, err := p.identifier()
				if err != nil {
					return nil, err
				}
				field.Members = append(field.Members, name)
				if p.peek() == "," {
					p.take()
				}
			}
			if len(field.Members) == 0 {
				return nil, p.errorf("empty bit group")
			}
			if err = p.expect("}"); err != nil {
				return nil, err
			}
		} else {
			if typ == "bit" {
				field.Optional = true
				field.Type = "flag"
				if p.peek() == "(" {
					p.take()
					word, err = p.identifier()
					if err != nil {
						return nil, err
					}
					field.Type = strings.ToLower(word)
					if field.Type == "record" || field.Type == "struct" {
						field.Reference, err = p.identifier()
						if err != nil {
							return nil, err
						}
					}
					if err = p.expect(")"); err != nil {
						return nil, err
					}
				}
			} else if typ == "record" || typ == "struct" {
				field.Reference, err = p.identifier()
				if err != nil {
					return nil, err
				}
				if typ == "struct" && p.peek() == "{" {
					p.take()
					nested, err := p.schemaFields(structs)
					if err != nil {
						return nil, err
					}
					if _, exists := structs[field.Reference]; exists {
						return nil, p.errorf("duplicate nested schema %q", field.Reference)
					}
					structs[field.Reference] = nested
					continue
				}
				if p.peek() == "[" {
					field.Repeated = true
					p.take()
					if p.peek() != "]" {
						extent := p.take().value
						if extent != "0..1" {
							return nil, p.errorf("unsupported original schema extent %q", extent)
						}
						field.MaxCount = 1
					}
					if err = p.expect("]"); err != nil {
						return nil, err
					}
				}
			}
			field.Name, err = p.identifier()
			if err != nil {
				return nil, err
			}
			switch field.Type {
			case "flag", "int", "float", "record", "string", "stringid", "file":
			case "struct":
				var found bool
				field.Fields, found = structs[field.Reference]
				if !found {
					return nil, p.errorf("missing nested schema %q", field.Reference)
				}
			default:
				return nil, p.errorf("unknown original schema type %q", field.Type)
			}
		}
		key := strings.ToLower(field.Name)
		if seen[key] {
			return nil, p.errorf("duplicate field schema %q", field.Name)
		}
		seen[key] = true
		fields = append(fields, field)
	}
	if err := p.expect("}"); err != nil {
		return nil, err
	}
	return fields, nil
}

func findAIField(fields []aiSchemaField, key string) (aiSchemaField, bool) {
	for _, field := range fields {
		if strings.EqualFold(field.Name, key) {
			return field, true
		}
	}
	return aiSchemaField{}, false
}

// validOriginalAINumber matches DBLexer.l's numeric token grammar. Canonical
// double serialization can use an exponent; original source input cannot.
func validOriginalAINumber(value string, decimal bool) bool {
	index := 0
	if strings.HasPrefix(value, "-") {
		index++
	}
	start := index
	for index < len(value) && value[index] >= '0' && value[index] <= '9' {
		index++
	}
	if index == start {
		return false
	}
	if decimal && index < len(value) && value[index] == '.' {
		index++
		for index < len(value) && value[index] >= '0' && value[index] <= '9' {
			index++
		}
	}
	return index == len(value)
}

func normalizeAIScalar(schema aiSchemaField, value string) (string, error) {
	switch schema.Type {
	case "int":
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return "", fmt.Errorf("%s requires signed 32-bit integer", schema.Name)
		}
		return strconv.FormatInt(n, 10), nil
	case "float":
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || !finiteOriginalAI(n) {
			return "", fmt.Errorf("%s requires finite original double", schema.Name)
		}
		return strconv.FormatFloat(n, 'g', -1, 64), nil
	case "bits":
		for _, member := range schema.Members {
			if strings.EqualFold(value, member) {
				return member, nil
			}
		}
		return "", fmt.Errorf("%s has unsupported bit %q", schema.Name, value)
	case "record", "stringid":
		if !validAIName(value) {
			return "", fmt.Errorf("%s requires identifier", schema.Name)
		}
	case "string", "file":
		if strings.ContainsAny(value, "\n\"") {
			return "", fmt.Errorf("%s contains a character absent from original quoted strings", schema.Name)
		}
	default:
		return "", fmt.Errorf("%s is not scalar", schema.Name)
	}
	return value, nil
}
