package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Local to one read-only validation call. Resolve at the first consumer so
// missing or malformed history is reported in the original check order.
// Borrowed cursors must not cross a write, context poll, factory or public
// callback. Never store the read on an inspector, session, request or State.
type participantValidationRead struct {
	slotCertificates *schedulerSlotCertificates
	state            *State
	runtime          *rules.RuntimeRules
	program          *rules.OriginalAIProgram
	actors           map[string]*NativeParticipantCursor
}

func (v *participantValidationRead) cursor(actor string) (*NativeParticipantCursor, error) {
	if c := v.actors[actor]; c != nil {
		return c, nil
	}
	catalog := validationCatalogForRuntime(v.runtime)
	catalog.verified = v.program
	c, err := validatedParticipantCursorWithCatalog(*v.state, actor, v.runtime, &catalog)
	if err == nil && c != nil {
		v.program = catalog.verified
		v.remember(c)
	}
	return c, err
}

func participantScan(s *State, admitted []*rules.RuntimeRules) participantValidationRead {
	scan := participantValidationRead{state: s}
	if len(admitted) != 0 {
		scan.runtime = admitted[0]
	}
	return scan
}

func (scan *participantValidationRead) loadRuntime() error {
	if scan.runtime != nil {
		return nil
	}
	r, err := readOnlyRuntimeForState(*scan.state)
	scan.runtime = r
	return err
}

func (v *participantValidationRead) remember(c *NativeParticipantCursor) {
	if v.actors == nil {
		v.actors = make(map[string]*NativeParticipantCursor)
	}
	v.actors[c.PlayerID] = c
}

func (v *participantValidationRead) verifiedProgram() (*rules.OriginalAIProgram, error) {
	if v.program != nil {
		return v.program, nil
	}
	p, err := v.runtime.NativeController.Program()
	if err == nil {
		v.program = p
	}
	return p, err
}

// A separately prepared runtime is not authority to reuse another runtime's admissions.
func (v *participantValidationRead) forRuntime(r *rules.RuntimeRules) *participantValidationRead {
	if v.runtime == r {
		return v
	}
	return &participantValidationRead{state: v.state, runtime: r}
}
