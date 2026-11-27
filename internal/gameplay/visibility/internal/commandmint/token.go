// Package commandmint confines construction of command sight projectors to visibility.
package commandmint

type Token struct{ minted bool }

func New() Token            { return Token{true} }
func (t Token) Valid() bool { return t.minted }
