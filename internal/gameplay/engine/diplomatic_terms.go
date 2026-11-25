package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"sort"
	"strings"
)

// The closed argument object is separate from AdvanceID for compatibility with
// existing research-stop terms. Only the selected native term may consume it.
type DiplomaticTermArgument struct {
	Gold      *int     `json:"gold,omitempty"`
	Pollution *int     `json:"pollution,omitempty"`
	Percent   *float64 `json:"percent,omitempty"`
	PlayerID  *string  `json:"player_id,omitempty"`
	CityID    *string  `json:"city_id,omitempty"`
}

func (a *DiplomaticTermArgument) UnmarshalJSON(raw []byte) error {
	var v DiplomaticTermArgument
	if err := decodeDiplomaticObject(raw, nil, map[string]any{"gold": &v.Gold, "pollution": &v.Pollution, "percent": &v.Percent, "player_id": &v.PlayerID, "city_id": &v.CityID}); err != nil {
		return err
	}
	*a = v
	return nil
}
func (t DiplomaticTerm) Clone() DiplomaticTerm {
	if t.Argument != nil {
		a := *t.Argument
		if a.Gold != nil {
			v := *a.Gold
			a.Gold = &v
		}
		a.Pollution = copyMapValue(a.Pollution)
		a.Percent = copyMapValue(a.Percent)
		a.PlayerID = copyMapValue(a.PlayerID)
		a.CityID = copyMapValue(a.CityID)
		t.Argument = &a
	}
	return t
}
func (p DiplomaticProposal) FirstTerm() DiplomaticTerm {
	return (DiplomaticTerm{Kind: p.Kind, AdvanceID: p.AdvanceID, Argument: p.Argument}).Clone()
}
func nativeGoldTerm(kind string) bool {
	return kind == "offer-give-gold" || kind == "request-give-gold"
}
func nativeAdvanceTerm(kind string) bool {
	return kind == "offer-give-advance" || kind == "request-give-advance"
}

// ValidateNativeDiplomaticTermShape admits a transport shape only, never
// ownership, resources, acceptance or an executable ordinary action.
func ValidateNativeDiplomaticTermShape(t DiplomaticTerm) error {
	if !validNativeTermKind(t.Kind) {
		return fmt.Errorf("unsupported native diplomatic term")
	}

	argumentType := nativeTermArgumentType(t.Kind)
	if argumentType == "OwnAdvance" || argumentType == "HisAdvance" || argumentType == "OwnStopResearch" || argumentType == "HisStopResearch" {
		if t.Argument != nil || t.AdvanceID == "" {
			return fmt.Errorf("native advance term requires only advance_id")
		}
		return nil
	}
	if t.AdvanceID != "" {
		return fmt.Errorf("unexpected advance_id")
	}
	if argumentType == "" {
		if t.Argument != nil {
			return fmt.Errorf("unexpected native term argument")
		}
		return nil
	}
	// Old experimental pollution-pact has no captured target. State validation
	// preserves its old profile; selected full terms below require explicit target.
	if t.Kind == "pollution-pact" && t.Argument == nil {
		return nil
	}
	if t.Argument == nil || nativeArgumentCount(t.Argument) != 1 {
		return fmt.Errorf("native term requires exactly its typed argument")
	}
	a := t.Argument
	switch argumentType {
	case "OwnGold", "HisGold":
		if a.Gold == nil || *a.Gold < 0 || *a.Gold > math.MaxInt32 {
			return fmt.Errorf("invalid native gold argument")
		}
	case "OwnPollution", "HisPollution":
		if a.Pollution == nil || *a.Pollution < 0 || *a.Pollution > math.MaxInt32 {
			return fmt.Errorf("invalid native pollution target")
		}
	case "Percent":
		if a.Percent == nil || math.IsNaN(*a.Percent) || math.IsInf(*a.Percent, 0) || *a.Percent < 0 || *a.Percent > 1 {
			return fmt.Errorf("invalid native weapon reduction fraction")
		}
	case "ThirdParty":
		if a.PlayerID == nil || *a.PlayerID == "" || len(*a.PlayerID) > 512 {
			return fmt.Errorf("invalid native third party")
		}
	case "OwnCity", "HisCity":
		if a.CityID == nil || *a.CityID == "" || len(*a.CityID) > 512 {
			return fmt.Errorf("invalid native city argument")
		}
	default:
		return fmt.Errorf("unsupported native argument type")
	}
	return nil
}
func nativeTermTransferParties(p DiplomaticProposal, term DiplomaticTerm) (giver, recipient string) {
	if strings.HasPrefix(term.Kind, "request-") {
		return p.ToPlayerID, p.FromPlayerID
	}
	return p.FromPlayerID, p.ToPlayerID
}

// Check all outgoing obligations against OWNED reserves BEFORE enacting FIRST.
// Incoming transfers cannot fund an otherwise unaffordable agreement; cumulative
// offers and FIRST requests cannot bypass the ordinary shared resource guard.
func preflightNativeDiplomaticTermEffects(s State, p DiplomaticProposal, terms []DiplomaticTerm) error {
	outgoing := map[string]int{}
	balances := map[string]int{}
	hasGold := false
	for _, term := range terms {
		hasGold = hasGold || nativeGoldTerm(term.Kind)
	}
	for _, actor := range []string{p.FromPlayerID, p.ToPlayerID} {
		n := nationForID(&s, nationForPlayer(s, actor))
		if n == nil {
			return fmt.Errorf("diplomatic payment owner unavailable")
		}
		if hasGold && (n.Gold < 0 || n.Gold > math.MaxInt32) {
			return fmt.Errorf("native diplomatic reserves outside source signed32")
		}
		balances[actor] = n.Gold
	}
	for _, term := range terms {
		if nativeAdvanceTerm(term.Kind) {
			giver, _ := nativeTermTransferParties(p, term)
			n := nationForID(&s, nationForPlayer(s, giver))
			if n == nil || !containsString(n.Advances, term.AdvanceID) {
				return fmt.Errorf("diplomatic advance transfer unavailable")
			}
		}
		if !nativeGoldTerm(term.Kind) {
			continue
		}
		if err := ValidateNativeDiplomaticTermShape(term); err != nil {
			return err
		}
		giver, recipient := nativeTermTransferParties(p, term)
		amount := *term.Argument.Gold
		if outgoing[giver] > math.MaxInt-amount {
			return fmt.Errorf("diplomatic payment overflow")
		}
		outgoing[giver] += amount
		n := nationForID(&s, nationForPlayer(s, giver))
		if outgoing[giver] > n.Gold {
			return fmt.Errorf("diplomatic payment unavailable")
		}
		if balances[recipient] > math.MaxInt32-amount {
			return fmt.Errorf("diplomatic recipient balance overflow")
		}
		balances[giver] -= amount
		balances[recipient] += amount
	}
	return nil
}
func enactNativeGoldTerm(s *State, p DiplomaticProposal, t DiplomaticTerm) {
	giver, recipient := nativeTermTransferParties(p, t)
	from := nationForID(s, nationForPlayer(*s, giver))
	to := nationForID(s, nationForPlayer(*s, recipient))
	from.Gold -= *t.Argument.Gold
	to.Gold += *t.Argument.Gold
}

func enactNativeAdvanceTerm(s *State, p DiplomaticProposal, t DiplomaticTerm) error {
	_, recipient := nativeTermTransferParties(p, t)
	n := nationForID(s, nationForPlayer(*s, recipient))
	if n == nil {
		return fmt.Errorf("diplomatic advance recipient unavailable")
	}
	// Original GrantAdvance increments bookkeeping before testing duplicates;
	// ordinary shared discovery must never duplicate an already-owned advance.
	if containsString(n.Advances, t.AdvanceID) {
		return nil
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if r == nil {
		return fmt.Errorf("diplomatic advance rules unavailable")
	}
	advance, known := r.Advance(t.AdvanceID)
	if !known {
		return fmt.Errorf("diplomatic advance unavailable")
	}
	if err := recordNativeAdvanceKnowledge(s, n, advance, r); err != nil {
		return err
	}
	n.Advances = append(n.Advances, advance.ID)
	sort.Strings(n.Advances)
	maybeEnterAdvanceAge(n, advance, *r)
	applyAdvanceTriggerFeat(s, n, advance, r)
	clearCompletedResearchGoal(n)
	if err := recordNativeResearchDiscovery(s, n, r, advance.ID); err != nil {
		return err
	}
	if n.ResearchTargetID == advance.ID {
		n.ResearchProgress = 0
		n.ResearchTargetID = nextResearchAdvance(*n, *r)
	}
	return nil
}
func validateNativeAdvanceTerm(s State, t DiplomaticTerm) error {
	r, err := runtimeRulesForState(s)
	if err != nil {
		return err
	}
	if r == nil {
		return fmt.Errorf("diplomatic advance rules unavailable")
	}
	if _, known := r.Advance(t.AdvanceID); !known {
		return fmt.Errorf("diplomatic advance is outside pinned catalog")
	}
	return nil
}

var nativeTermArguments = func() map[string]string {
	m := map[string]string{}
	for _, d := range rules.NativeDiplomaticTermDefinitions() {
		m[d.Kind] = d.Argument
	}
	return m
}()

func nativeTermArgumentType(kind string) string { return nativeTermArguments[kind] }
func nativeArgumentCount(a *DiplomaticTermArgument) int {
	n := 0
	if a.Gold != nil {
		n++
	}
	if a.Pollution != nil {
		n++
	}
	if a.Percent != nil {
		n++
	}
	if a.PlayerID != nil {
		n++
	}
	if a.CityID != nil {
		n++
	}
	return n
}
func extendedNativeTermKind(kind string) bool {
	_, known := nativeTermArguments[kind]
	return known && !validNativePactKind(kind) && !isResearchStopKind(kind) && !nativeGoldTerm(kind) && !nativeAdvanceTerm(kind) && !nativeMapTerm(kind)
}
