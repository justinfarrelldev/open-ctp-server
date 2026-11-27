// Package mapmint confines construction of Map projectors to visibility.
package mapmint

type Token struct{ minted bool }

func New() Token            { return Token{true} }
func (t Token) Valid() bool { return t.minted }
