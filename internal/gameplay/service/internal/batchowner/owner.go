// Package batchowner is internal to the authoritative command service. In
// particular an arbitrary engine policy factory cannot acquire an Owner.
package batchowner

type Owner struct{ locked bool }

func Locked() Owner            { return Owner{true} }
func (o Owner) IsLocked() bool { return o.locked }

// Submission is never lent to readers or callbacks; only the service binds the SQL verifier.
type Submission struct{ valid bool }

func Submitting() Submission     { return Submission{true} }
func (s Submission) Valid() bool { return s.valid }
