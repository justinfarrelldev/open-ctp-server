package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// SlicSegment::GEVHookCallback438–468 initializes result to Continue. A truly
// empty live body changes neither result nor gameplay. This headless closure
// excludes debugger breaks and every statement; it is not a SLIC interpreter.
func nativeEmptySLICRegistration(source, event string) (string, error) {
	return nativeSLICRegistrationWithBody(source, event, nil)
}

func nativeSLICRegistrationWithBody(source, event string, body []string) (string, error) {
	live, known := nativeSourceScriptLiveText(source)
	if !known {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	tokens := nativeSourceSLICTokens(live)
	depth := 0
	name := ""
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if strings.EqualFold(token, "HandleEvent") {
			if i+7 >= len(tokens) || tokens[i+1] != "(" || tokens[i+3] != ")" {
				return "", ErrNativeSourceTurnCallbacksUnavailable
			}
			if strings.EqualFold(tokens[i+2], event) {
				quoted := tokens[i+4]
				end := i + 7 + len(body)
				if depth != 0 || tokens[i+2] != event || len(quoted) < 3 || quoted[0] != '\'' || quoted[len(quoted)-1] != '\'' || tokens[i+5] != "pre" || tokens[i+6] != "{" || end >= len(tokens) || tokens[end] != "}" || !slices.Equal(tokens[i+7:end], body) || name != "" {
					return "", ErrNativeSourceTurnCallbacksUnavailable
				}
				candidate := quoted[1 : len(quoted)-1]
				for j, c := range []byte(candidate) {
					if j == 0 && !sourceSLICIdentifierStart(c) || !sourceSLICIdentifierByte(c) {
						return "", ErrNativeSourceTurnCallbacksUnavailable
					}
				}
				name = candidate
			}
		}
		if token == "{" {
			depth++
		}
		if token == "}" {
			depth--
			if depth < 0 {
				return "", ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	if depth != 0 {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	return name, nil
}

func nativeNegotiationScriptCallbacks(r *rules.RuntimeRules, kind NativeSourceEventKind) ([]NativeSourceCallbackKind, error) {
	event := ""
	switch kind {
	case NativeSourceEventFearMotivation:
		event = "FearMotivation"
	case NativeSourceEventDesireMotivation:
		event = "DesireMotivation"
	case NativeSourceEventReactionMotivation:
		event = "ReactionMotivation"
	default:
		return nil, ErrNativeSourceFrameUnavailable
	}
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	var callbacks []NativeSourceCallbackKind
	for _, file := range r.CombatModifierAbsence.Files {
		name, err := nativeEmptySLICRegistration(file.Source, event)
		if err != nil {
			return nil, err
		}
		if name != "" {
			// Multiple source files/handlers need actual include-position registration
			// chronology; do not infer it from the flattened file inventory.
			if len(callbacks) != 0 {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			callbacks = append(callbacks, NativeSourceCallbackKind(fmt.Sprintf("empty-slic-pre:%s:%s", r.CombatModifierAbsence.SourceHash, name)))
		}
	}
	// civapp2142–2153 initializes C++ callbacks before gameinit1165 loads SLIC.
	// A later equal-priority PRE inserts BEFORE the C++ PRE callbacks.
	return callbacks, nil
}
