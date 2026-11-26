package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// Fork the captured world for validation of a specific archived transition.
// Propagate each new identity digest to the retained wire references. Embedded
// allocation checkpoints are opaque bytes; the Sort test reissues its three.
func forkSchedulerWindowGame(t *testing.T, s State) State {
	t.Helper()
	s.AIControl.GameID++
	var replacements []string
	for i := range s.Nations {
		p := s.Nations[i].NativeIdentity
		if p == nil {
			continue
		}
		old, err := NativePlayerIdentityHash(*p)
		if err != nil {
			t.Fatal(err)
		}
		p.GameID = s.AIControl.GameID
		next, err := NativePlayerIdentityHash(*p)
		if err != nil {
			t.Fatal(err)
		}
		replacements = append(replacements, old, next)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var game State
	rebound := strings.NewReplacer(replacements...).Replace(string(raw))
	if err := json.NewDecoder(strings.NewReader(rebound)).Decode(&game); err != nil {
		t.Fatal(err)
	}
	return game
}
