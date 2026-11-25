package engine

// Expected ordinary route refusal, distinct from unknown/malformed native
// history, cancellation or unsafe arithmetic. Message remains the existing
// ordinary human/AI error; only owning source event execution consumes Code.
type nativeTradeBodyRejection struct {
	code    string
	message string
	cause   error
}

func (e *nativeTradeBodyRejection) Error() string { return e.message }
func (e *nativeTradeBodyRejection) Unwrap() error { return e.cause }
func nativeTradeRejected(code, message string) error {
	return &nativeTradeBodyRejection{code: code, message: message}
}
