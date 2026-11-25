package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceHostPolicy declares the adapter's control semantics, not observed
// C++ globals. HTTP mode and NetworkGame's victory restriction are unrelated.
type NativeSourceHostPolicy string

const NativeSourceHostStandaloneHeadless NativeSourceHostPolicy = "standalone-headless"
const nativeSourceHostContextVersion = "ctp2-server-source-host-v1"

type NativeSourceTurnOptions struct {
	HostPolicy NativeSourceHostPolicy
}

// Data only: no callback, proposal, body or admission authority. The birth
// frontier remains fixed while the containing current source frame advances.
type ownedNativeSourceHostContext struct {
	Version         string                 `json:"version"`
	Policy          NativeSourceHostPolicy `json:"policy"`
	GameID          int64                  `json:"game_id"`
	RulesHash       string                 `json:"rules_hash"`
	CatalogHash     string                 `json:"catalog_hash"`
	BirthGeneration uint64                 `json:"birth_generation"`
	BirthTurn       int                    `json:"birth_turn"`
	BirthRevision   int64                  `json:"birth_revision"`
	BirthSequence   int64                  `json:"birth_sequence"`
}

func (v *ownedNativeSourceHostContext) UnmarshalJSON(raw []byte) error {
	type plain ownedNativeSourceHostContext
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*v = ownedNativeSourceHostContext(next)
	return nil
}

func validateNativeSourceHostContext(s State, r *rules.RuntimeRules) error {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.HostContext == nil {
		return nil
	}
	v := s.NativeSourceTurn.HostContext
	if r == nil {
		var err error
		r, err = runtimeRulesForState(s)
		if err != nil {
			return err
		}
	}
	if r == nil || r.NativeController == nil || s.AIControl == nil || s.AIControl.GameID < 1 || v.Version != nativeSourceHostContextVersion || v.Policy != NativeSourceHostStandaloneHeadless || v.GameID != s.AIControl.GameID || v.RulesHash != s.Rules.ContentHash || v.RulesHash != s.AIControl.RulesHash || v.CatalogHash != r.NativeController.CatalogHash || v.CatalogHash != s.AIControl.CatalogHash || v.BirthGeneration != 1 || v.BirthTurn != 1 || v.BirthRevision != 0 || v.BirthSequence != 0 {
		return fmt.Errorf("invalid native source host policy namespace/birth")
	}
	for _, p := range s.Players {
		identity, err := nativeIdentityFor(s, p.ID, r)
		if err != nil || identity == nil {
			return fmt.Errorf("native source host policy lacks participant identity")
		}
	}
	return nil
}
