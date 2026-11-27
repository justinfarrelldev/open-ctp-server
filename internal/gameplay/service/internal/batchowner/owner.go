// Package batchowner is internal to the authoritative command service. In
// particular an arbitrary engine policy factory cannot acquire an Owner.
package batchowner

type Owner struct{ locked bool }

func Locked() Owner            { return Owner{true} }
func (o Owner) IsLocked() bool { return o.locked }
