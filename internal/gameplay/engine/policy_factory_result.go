package engine

import "fmt"

// NativePolicyFactoryResult is either an already built special-case admission
// (still subject to post-factory validation), or ordinary policy data for the
// engine to validate after control returns. A decision is not an admission.
type NativePolicyFactoryResult struct {
	admission *NativeParticipantProgressAdmission
	decision  *nativePolicyDecision
}
type nativePolicyDecision struct {
	origin      *nativeParticipantProgressOrigin
	disposition NativeParticipantPolicyDisposition
	body        *NativeParticipantPolicyBody
}

// NewNativePolicyDecision owns the factory's result, including its original
// request binding. It grants no permission to execute or advance a phase.
func NewNativePolicyDecision(request NativeParticipantProgressRequest, disposition NativeParticipantPolicyDisposition, body *NativeParticipantPolicyBody) (*NativePolicyFactoryResult, error) {
	origin, err := nativePolicyOrigin(request)
	if err != nil {
		return nil, err
	}
	if body != nil {
		copy := *body
		cmd := cloneNativeProgressCommand(Command{Payload: body.Payload, AI: body.Work})
		copy.Payload, copy.Work = cmd.Payload, cmd.AI
		body = &copy
	}
	return &NativePolicyFactoryResult{decision: &nativePolicyDecision{origin, disposition, body}}, nil
}

func NativePreparedPolicyResult(a *NativeParticipantProgressAdmission, err error) (*NativePolicyFactoryResult, error) {
	if err != nil {
		return nil, err
	}
	return &NativePolicyFactoryResult{admission: a}, nil
}

// Admission performs the ordinary builder checks for callers that require a
// synchronous factory. Such admissions are checked again if subsequently
// returned through a borrowed factory boundary.
func (r *NativePolicyFactoryResult) Admission() (*NativeParticipantProgressAdmission, error) {
	if r == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if d := r.decision; d != nil {
		return policyAdmissionForOrigin(d.origin, d.disposition, d.body)
	}
	return r.admission, nil
}

func (r *NativePolicyFactoryResult) afterFactory(origin *nativeParticipantProgressOrigin) (*NativeParticipantProgressAdmission, error) {
	// The builder reopens the live callback after the last borrowed call. No
	// borrowed code runs between this check and returning its admission.
	if r != nil && r.decision != nil && r.decision.origin == origin {
		return r.Admission()
	}
	if r == nil || r.admission == nil || r.admission.origin != origin {
		return nil, fmt.Errorf("source policy returned foreign admission")
	}
	if err := origin.checkCallbackAfterFactory(); err != nil {
		return nil, err
	}
	return r.admission, nil
}

func (s Sources) hasNativePolicyFactory() bool {
	return s.PrepareNativePolicyResult != nil || s.PrepareNativeParticipantProgress != nil
}
