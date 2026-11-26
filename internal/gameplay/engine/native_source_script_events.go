package engine

import (
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Absence of a SLIC event registration, not absence of every textual mention or
// function call. EndTurn() in an unrelated message action is not an EndTurn GEV
// hook. The pinned include closure remains unchanged and fully validated.
func nativeSourceScriptsExcludeEvent(runtime *rules.RuntimeRules, event string) bool {
	if event == "" {
		return false
	}
	return scriptsExclude(runtime, scriptAbsenceQuery{event: event, registration: true}, scriptsExcludeRegistration)
}
func scriptsExcludeRegistration(profile *rules.RuntimeCombatModifierAbsence, event string) bool {
	for _, file := range profile.Files {
		live, known := nativeSourceScriptLiveText(file.Source)
		if !known {
			return false
		}
		tokens := nativeSourceSLICTokens(live)
		for i, token := range tokens {
			if !strings.EqualFold(token, "HandleEvent") {
				continue
			}
			if i+3 >= len(tokens) || tokens[i+1] != "(" || tokens[i+3] != ")" || tokens[i+2] == "" || !sourceSLICIdentifierStart(tokens[i+2][0]) {
				return false
			}
			if strings.EqualFold(tokens[i+2], event) {
				return false
			}
		}
	}
	return true
}

func sourceSLICIdentifierStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func sourceSLICIdentifierByte(c byte) bool {
	return sourceSLICIdentifierStart(c) || c >= '0' && c <= '9'
}
