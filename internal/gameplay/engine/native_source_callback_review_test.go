package engine

import "testing"

// This is country-family classification only, not proof of callback entry.
// Other semantic families must be selected from their actual event, never from
// a default that turns every non-country command into MatchResources.
func TestNativeCountryCallbackDoesNotAuthorizeOtherFamilies(t *testing.T) {
	for command, want := range map[string]NativeSourceCallbackKind{
		CommandSetGovernment:      NativeSourceCallbackGovernment,
		CommandSetPublicWorksRate: NativeSourceCallbackPublicWorks,
		CommandSetScienceRate:     NativeSourceCallbackScience,
		CommandSetResearch:        NativeSourceCallbackResearch,
	} {
		got, known := nativeCountryCallbackForCommand(command)
		if !known || got != want {
			t.Fatalf("%s: %q, %v", command, got, known)
		}
	}
	for _, command := range []string{CommandMoveUnit, CommandPass, CommandNoop, "propose-agreement", "unrecognized"} {
		if got, known := nativeCountryCallbackForCommand(command); known || got != "" {
			t.Fatalf("non-country %s gained callback authority %q", command, got)
		}
	}
}
