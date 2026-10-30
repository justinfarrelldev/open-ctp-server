package retail

import (
	"context"
	"fmt"
	"strings"
)

const MaxResearchOfferAdvances = 1 << 20
const MaxResearchOfferAge = 1000
const MaxResearchOfferPrerequisiteEdges = 1 << 20

// Advances are in ORIGINAL DB ordinal order, not ID/strategy/preference order.
// Ages are exact retained turns-since-offered, never reconstructed from current
// prerequisites. AgeAllowed includes the known network/end-age gate; ModAllowed
// is the known CanPlayerHaveAdvance result, not an assumed absent callback.
type ResearchOfferAdvance struct {
	ID                            string
	Owned, AgeAllowed, ModAllowed bool
	Prerequisites                 []int
}
type ResearchOfferInput struct {
	Advances            []ResearchOfferAdvance
	Ages                []uint16
	MinChoices, JustGot int
}
type ResearchOfferResult struct {
	Offered     []bool
	Ages        []uint16
	JustEnabled int
}

// ResetResearchOffers ports Advances::ResetCanResearch, excluding AI-053's
// byte-count memmove and uint16 histogram overflow. The injected RNG belongs to
// the ordinary mechanics transaction; this kernel owns no RNG or mutable state.
// On error no partial result is publishable. Caller must discard its RNG trial
// on failure too: an arbitrary externally supplied RNG cannot be rolled back here.
func ResetResearchOffers(ctx context.Context, in ResearchOfferInput, draw func(int) (int, error)) (ResearchOfferResult, error) {
	var zero ResearchOfferResult
	if ctx == nil {
		return zero, fmt.Errorf("research offers need context")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	n := len(in.Advances)
	if n == 0 || n > MaxResearchOfferAdvances || len(in.Ages) != n || in.MinChoices < 0 || in.MinChoices > MaxResearchOfferAdvances || in.JustGot < -1 || in.JustGot >= n || draw == nil {
		return zero, fmt.Errorf("invalid research offering frame")
	}
	if in.JustGot >= 0 && !in.Advances[in.JustGot].Owned {
		return zero, fmt.Errorf("just acquired research advance is not owned")
	}
	ids := make(map[string]bool, n)
	edges := 0
	for i, advance := range in.Advances {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		id := strings.ToLower(advance.ID)
		if strings.TrimSpace(id) == "" || strings.TrimSpace(id) != id || ids[id] || in.Ages[i] > MaxResearchOfferAge || len(advance.Prerequisites) > MaxResearchOfferAdvances {
			return zero, fmt.Errorf("invalid research offering advance/age")
		}
		ids[id] = true
		edges += len(advance.Prerequisites)
		if edges > MaxResearchOfferPrerequisiteEdges {
			return zero, fmt.Errorf("research prerequisite work exceeds bound")
		}
		for _, prereq := range advance.Prerequisites {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			if prereq < 0 || prereq >= n {
				return zero, fmt.Errorf("research prerequisite ordinal outside admitted DB")
			}
		}
	}
	out := ResearchOfferResult{Offered: make([]bool, n), Ages: append([]uint16(nil), in.Ages...)}
	count := 0
	for i, advance := range in.Advances {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if advance.Owned || !advance.AgeAllowed || !advance.ModAllowed {
			continue
		}
		eligible, justEnabled := true, false
		for _, prereq := range advance.Prerequisites {
			// Source self-prerequisite explicitly makes this unavailable, even if the
			// caller has inconsistent ownership or another prerequisite was just got.
			if prereq == i {
				eligible = false
				continue
			}
			if !in.Advances[prereq].Owned {
				eligible = false
			}
			if prereq == in.JustGot {
				justEnabled = true
			}
		}
		if !eligible {
			continue
		}
		out.Offered[i] = true
		count++
		if justEnabled {
			out.JustEnabled++
			out.Ages[i] = MaxResearchOfferAge
		} else if out.Ages[i] < MaxResearchOfferAge {
			out.Ages[i]++
		}
	}
	if count > in.MinChoices {
		// Wide counts avoid the source uint16 overflow at 65,536 equal-age records.
		var histogram [MaxResearchOfferAge + 1]int
		for i, offered := range out.Offered {
			if offered {
				histogram[out.Ages[i]]++
			}
		}
		cutoff, total := MaxResearchOfferAge, 0
		for age := MaxResearchOfferAge; age >= 0; age-- {
			total += histogram[age]
			if total >= in.MinChoices {
				cutoff = age
				break
			}
		}
		chosen := 0
		for i, offered := range out.Offered {
			if !offered {
				continue
			}
			if int(out.Ages[i]) < cutoff {
				out.Offered[i] = false
				if out.Ages[i] < MaxResearchOfferAge {
					out.Ages[i]++
				}
			} else {
				chosen++
			}
		}
		if chosen != in.MinChoices {
			offered := 0
			for age := MaxResearchOfferAge; age >= cutoff; age-- {
				if histogram[age] == 0 {
					continue
				}
				if offered+histogram[age] <= in.MinChoices {
					offered += histogram[age]
					continue
				}
				keep := in.MinChoices - offered
				possible := make([]int, 0, histogram[age])
				for i, enabled := range out.Offered {
					if enabled && int(out.Ages[i]) == age {
						possible = append(possible, i)
					}
				}
				// A rank-select live-slot index implements exact stable removal without
				// quadratic suffix copies. Each RNG bound/order remains source-identical
				// to the safe corrected uint32-array delete, NOT the original corruption.
				slots := newResearchOfferSlots(len(possible))
				for slots.remaining > keep {
					if err := ctx.Err(); err != nil {
						return zero, err
					}
					rank, err := draw(slots.remaining)
					if err != nil {
						return zero, err
					}
					if rank < 0 || rank >= slots.remaining {
						return zero, fmt.Errorf("research RNG result outside requested bound")
					}
					out.Offered[possible[slots.remove(rank)]] = false
				}
				break
			}
		}
	}
	for i, offered := range out.Offered {
		if offered {
			out.Ages[i] = 0
		}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return out, nil
}

type researchOfferSlots struct {
	tree      []int
	remaining int
}

func newResearchOfferSlots(n int) *researchOfferSlots {
	s := &researchOfferSlots{tree: make([]int, n+1), remaining: n}
	for i := 1; i <= n; i++ {
		s.tree[i] = i & -i
	}
	return s
}
func (s *researchOfferSlots) remove(rank int) int {
	index := 0
	step := 1
	for step < len(s.tree) {
		step <<= 1
	}
	for ; step > 0; step >>= 1 {
		next := index + step
		if next < len(s.tree) && s.tree[next] <= rank {
			rank -= s.tree[next]
			index = next
		}
	}
	for i := index + 1; i < len(s.tree); i += i & -i {
		s.tree[i]--
	}
	s.remaining--
	return index
}
