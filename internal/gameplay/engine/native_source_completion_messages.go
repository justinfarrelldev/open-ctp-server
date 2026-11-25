package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
	"strings"
)

// String literals remain indivisible tokens. A textual mention inside a quoted
// message must never certify a real SLIC definition/registration as absent.
func nativeSourceSLICTokens(live string) []string {
	tokens := []string{}
	for i := 0; i < len(live); {
		c := live[i]
		if c == '\'' || c == '"' {
			quote, start := c, i
			i++
			for i < len(live) {
				if live[i] == '\\' {
					i += 2
					continue
				}
				if live[i] == quote {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, live[start:i])
		} else if c == ' ' || c == '\t' || c == '\n' || c == '\r' && i+1 < len(live) && live[i+1] == '\n' {
			// slic.l skips space/tab/newline. CRLF is the source text-mode
			// line ending, not permission to erase other control tokens.
			i++
		} else if sourceSLICIdentifierByte(c) {
			start := i
			for i < len(live) && sourceSLICIdentifierByte(live[i]) {
				i++
			}
			tokens = append(tokens, live[start:i])
		} else {
			tokens = append(tokens, live[i:i+1])
			i++
		}
	}
	return tokens
}

// These two actual completion symbols only install presentation. EyePoint's
// click callback is NOT executed here and confers no server selection authority.
// A custom inline gameplay statement/duplicate definition is an unjoined branch,
// not something a headless server may silently omit. Files are the complete
// validated selected include closure; a genuinely absent symbol executes none.
func nativeSourceUnitCompletionMessagesClosed(r *rules.RuntimeRules) bool {
	return nativeSourcePresentationMessagesClosed(r, map[string][]string{
		"38unitcompleted":           nativeSourceSLICTokens(`Text(ID_NEW_UNIT_COMPLETED);Duration(1);MessageType("NEXT_UNIT_ICON");EyePoint(city[0],city[0].owner,'OpenProductionCallback');`),
		"38unitcompletedqueueempty": nativeSourceSLICTokens(`Text(ID_UNIT_COMPLETED_QUEUE_EMPTY);Duration(1);MessageType("WASTING_WORK");EyePoint(city[0],city[0].owner,'OpenProductionCallback');`),
	})
}

func nativeSourcePresentationMessagesClosed(r *rules.RuntimeRules, expected map[string][]string) bool {
	return nativeSourcePresentationMessagesMatch(r, expected, false)
}

func nativeSourcePresentationMessagesMatch(r *rules.RuntimeRules, expected map[string][]string, requireAll bool) bool {
	if r == nil || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return false
	}
	seen := map[string]bool{}
	for _, file := range r.CombatModifierAbsence.Files {
		live, known := nativeSourceScriptLiveText(file.Source)
		if !known {
			return false
		}
		tokens := nativeSourceSLICTokens(live)
		for i, token := range tokens {
			if len(token) < 2 || (token[0] != '\'' && token[0] != '"') {
				continue
			}
			name := strings.ToLower(token[1 : len(token)-1])
			body, selected := expected[name]
			if !selected {
				continue
			}
			definition := i+1 < len(tokens) && tokens[i+1] == "{"
			if i > 0 && len(tokens[i-1]) > 0 && sourceSLICIdentifierStart(tokens[i-1][0]) {
				definition = true
			}
			if !definition {
				continue
			}
			if i+1 >= len(tokens) || tokens[i+1] != "{" {
				return false
			}
			if i == 0 || !strings.EqualFold(tokens[i-1], "messagebox") || seen[name] {
				return false
			}
			seen[name] = true
			end := i + 2
			depth := 1
			for ; end < len(tokens); end++ {
				if tokens[end] == "{" {
					depth++
				}
				if tokens[end] == "}" {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if depth != 0 || !slices.Equal(body, tokens[i+2:end]) {
				return false
			}
		}
	}
	return !requireAll || len(seen) == len(expected)
}
