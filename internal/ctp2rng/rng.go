// Package ctp2rng ports gs/utility/RandGen.cpp. Retail gameplay owns one shared,
// persisted generator; legacy/synthetic games keep their existing RNG policy.
package ctp2rng

import "errors"

const Version = "ctp2-subtractive-v1"
const big int32 = 1000000000
const initial int32 = 161803398

// State replaces the original serialized pointers with checked buffer indices.
// Buffer[0] is intentionally unused by Next. Do not substitute a generic ran3
// library: CTP2 warms indices 1..54 (not 1..55), which changes the sequence.
type State struct {
	Version string    `json:"version"`
	Seed    int32     `json:"seed"`
	Buffer  [56]int32 `json:"buffer"`
	First   int       `json:"first"`
	Second  int       `json:"second"`
	Calls   uint64    `json:"calls"`
}

func New(seed int32) State {
	s := State{Version: Version, Seed: seed, First: 0, Second: 31}
	// Define the original 32-bit wrap/mask explicitly, including negative seeds.
	mj := int32((uint32(initial)-uint32(seed))&0x7fffffff) % big
	s.Buffer[55] = mj
	mk := int32(1)
	for i := 1; i <= 54; i++ {
		j := 21 * i % 55
		s.Buffer[j] = mk
		mk = mj - mk
		if mk < 0 {
			mk += big
		}
		mj = s.Buffer[j]
	}
	for i := 0; i < 4; i++ {
		for j := 1; j <= 54; j++ {
			s.Buffer[j] -= s.Buffer[1+(j+30)%55]
			if s.Buffer[j] < 0 {
				s.Buffer[j] += big
			}
		}
	}
	return s
}

func (s *State) Raw() uint64 {
	s.First++
	if s.First == 56 {
		s.First = 1
	}
	s.Second++
	if s.Second == 56 {
		s.Second = 1
	}
	s.Buffer[s.First] -= s.Buffer[s.Second]
	if s.Buffer[s.First] < 0 {
		s.Buffer[s.First] += big
	}
	s.Calls++
	return uint64(s.Buffer[s.First])
}

// Next is exactly Next()%range, including consuming a draw for range=1. Invalid
// zero/negative bounds are rejected safely instead of reproducing division by
// zero; production callers validate eligibility before requesting a draw.
func (s *State) Next(bound int) int {
	if bound <= 0 {
		return 0
	}
	return int(s.Raw() % uint64(bound))
}

func (s State) Validate() error {
	if s.Version != Version || s.First < 0 || s.First > 55 || s.Second < 0 || s.Second > 55 {
		return errors.New("invalid original CTP2 RNG state")
	}
	first, second := 0, 31
	if s.Calls > 0 {
		first = int((s.Calls-1)%55) + 1
		second = int((s.Calls%55+30)%55) + 1
	}
	if s.First != first || s.Second != second || s.Buffer[0] != 0 {
		return errors.New("invalid original CTP2 RNG indices")
	}
	for _, value := range s.Buffer {
		if value < 0 || value >= big {
			return errors.New("invalid original CTP2 RNG buffer")
		}
	}
	return nil
}
