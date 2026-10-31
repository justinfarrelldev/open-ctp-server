package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual same-owner callback span around one ordinary body. It authenticates
// references only when joined to source history; it never authorizes execution.
type AIPhysicalBodyLifecycleSpan struct {
	Version            string `json:"version"`
	NativeIdentityHash string `json:"native_identity_hash"`
	BeforeMutation     uint64 `json:"before_mutation"`
	AfterMutation      uint64 `json:"after_mutation"`
}

func (s *AIPhysicalBodyLifecycleSpan) UnmarshalJSON(raw []byte) error {
	var v AIPhysicalBodyLifecycleSpan
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "native_identity_hash": &v.NativeIdentityHash, "before_mutation": &v.BeforeMutation, "after_mutation": &v.AfterMutation}); err != nil {
		return err
	}
	if err := validateAIPhysicalLifecycleSpan(&v, rules.NativePhysicalOrderVersion); err != nil {
		return err
	}
	*s = v
	return nil
}
func validateAIPhysicalLifecycleSpan(s *AIPhysicalBodyLifecycleSpan, physicalVersion string) error {
	if s == nil {
		return nil
	}
	if physicalVersion != rules.NativePhysicalOrderVersion || s.Version != NativeLifecycleJournalVersion || !aiHashValid(s.NativeIdentityHash) || s.BeforeMutation > s.AfterMutation {
		return fmt.Errorf("invalid/unbound physical body lifecycle span")
	}
	return nil
}
