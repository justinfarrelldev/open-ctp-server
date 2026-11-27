package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticWarClockVersion = "ctp2-source-diplomatic-war-clock-v1"

// This is the ordinary shared AgreementMatrix war chronology, NOT AI memory or
// Phase.Turn dates. Nil Wars on an older cache is UNKNOWN, never a never-war proof.
type NativeDiplomaticWarHistory struct {
	Version string                `json:"version"`
	Pairs   []NativeSourceWarPair `json:"pairs"`
}
type NativeSourceWarPair struct {
	A    string                   `json:"a"`
	B    string                   `json:"b"`
	Last *NativeSourceWarInterval `json:"last,omitempty"`
}
type NativeSourceWarInterval struct {
	Start NativeSourceWarDate  `json:"start"`
	End   *NativeSourceWarDate `json:"end,omitempty"`
}

// A stamp records the actual selected global source clock and frontier. It is
// retained evidence, not a caller permission token or a substitute for replay.
type NativeSourceWarDate struct {
	Round           int32  `json:"round"`
	SelectedActor   string `json:"selected_actor"`
	EventSerial     uint64 `json:"event_serial"`
	FrameGeneration uint64 `json:"frame_generation"`
	Revision        int64  `json:"revision"`
	Sequence        int64  `json:"sequence"`
}

func (p *NativeDiplomaticWarHistory) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticWarHistory
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticWarHistory(v)
	return nil
}
func (p *NativeSourceWarPair) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceWarPair
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeSourceWarPair(v)
	return nil
}
func (p *NativeSourceWarInterval) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceWarInterval
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeSourceWarInterval(v)
	return nil
}
func (p *NativeSourceWarDate) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceWarDate
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeSourceWarDate(v)
	return nil
}
func cloneNativeDiplomaticWars(p *NativeDiplomaticWarHistory) *NativeDiplomaticWarHistory {
	if p == nil {
		return nil
	}
	next := *p
	next.Pairs = append([]NativeSourceWarPair{}, p.Pairs...)
	for n := range next.Pairs {
		next.Pairs[n] = cloneNativeSourceWarPair(next.Pairs[n])
	}
	return &next
}
func cloneNativeSourceWarPair(pair NativeSourceWarPair) NativeSourceWarPair {
	if pair.Last != nil {
		interval := *pair.Last
		interval.End = copyMapValue(interval.End)
		pair.Last = &interval
	}
	return pair
}
func nativeWarPairIndex(p *NativeDiplomaticWarHistory, a, b string) int {
	if p == nil {
		return -1
	}
	for n, row := range p.Pairs {
		if row.A == a && row.B == b || row.A == b && row.B == a {
			return n
		}
	}
	return -1
}
func nativeWarPairCohort(s State) ([]NativeSourceWarPair, error) {
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return nil, err
	}
	rows := []NativeSourceWarPair{}
	for i, a := range cohort {
		if *a.NativeIndex == 0 {
			continue
		}
		for _, b := range cohort[i+1:] {
			if *b.NativeIndex != 0 {
				rows = append(rows, NativeSourceWarPair{A: a.ID, B: b.ID})
			}
		}
	}
	return rows, nil
}

// Called only from the genuine all-participant constructor, before events.
// Source0's permanent hostility is not a fabricated normal-country agreement.
func constructNativeDiplomaticWars(s State, r *rules.RuntimeRules) (*NativeDiplomaticWarHistory, error) {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil, nil
	}
	rows, err := nativeWarPairCohort(s)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if playersAtWar(s, row.A, row.B) {
			return nil, fmt.Errorf("source war constructor cannot infer existing war history")
		}
	}
	return &NativeDiplomaticWarHistory{Version: NativeDiplomaticWarClockVersion, Pairs: rows}, nil
}
func extendBornNativeDiplomaticWars(s State, old *NativeDiplomaticWarHistory, actor string) (*NativeDiplomaticWarHistory, error) {
	if old == nil {
		return nil, nil
	} // No backfill of a legacy missing baseline.
	rows, err := nativeWarPairCohort(s)
	if err != nil {
		return nil, err
	}
	next := cloneNativeDiplomaticWars(old)
	next.Pairs = rows
	for n, row := range rows {
		at := nativeWarPairIndex(old, row.A, row.B)
		if at >= 0 {
			next.Pairs[n] = cloneNativeSourceWarPair(old.Pairs[at])
			continue
		}
		if row.A != actor && row.B != actor || playersAtWar(s, row.A, row.B) {
			return nil, fmt.Errorf("late source war birth cannot repair unknown pairs")
		}
	}
	return next, nil
}
func validateNativeDiplomaticWars(s State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeDiplomaticWars()
}

func (read *participantValidationRead) validateNativeDiplomaticWars() error {
	s, r := *read.state, read.runtime
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil {
		return nil
	}
	p := s.NativeDiplomacy.Wars
	parent := s.NativeDiplomacy
	if !nativeDiplomaticParticipantSelected(r) || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || parent.Version != rules.NativeDiplomaticParticipantVersion || parent.RulesHash != s.Rules.ContentHash || s.DiplomaticProtocol == nil || parent.GameID != s.DiplomaticProtocol.GameID || parent.CatalogHash != s.DiplomaticProtocol.CatalogHash || p.Version != NativeDiplomaticWarClockVersion || p.Pairs == nil || s.NativeSourceTurn == nil {
		return fmt.Errorf("unbound native source war history")
	}
	expected, err := nativeWarPairCohort(s)
	if err != nil {
		return err
	}
	if len(expected) != len(p.Pairs) {
		return fmt.Errorf("incomplete source war pair cohort")
	}
	checkDate := func(d NativeSourceWarDate) error { return read.validateNativeSourceDiplomaticDate(d) }
	for n, row := range p.Pairs {
		if row.A != expected[n].A || row.B != expected[n].B {
			return fmt.Errorf("source war pair order rebound")
		}
		active := playersAtWar(s, row.A, row.B)
		if row.Last == nil {
			if active {
				return fmt.Errorf("active war lacks actual source start")
			}
			continue
		}
		if err := checkDate(row.Last.Start); err != nil {
			return err
		}
		if row.Last.End != nil {
			if err := checkDate(*row.Last.End); err != nil {
				return err
			}
			if row.Last.End.Round < row.Last.Start.Round || row.Last.End.Revision < row.Last.Start.Revision || row.Last.End.Sequence < row.Last.Start.Sequence || row.Last.End.FrameGeneration < row.Last.Start.FrameGeneration {
				return fmt.Errorf("source war ends before its start")
			}
		}
		if active != (row.Last.End == nil) {
			return fmt.Errorf("source war interval disagrees with actual treaty")
		}
	}
	return nil
}

// Body scopes are usable only in the actual current locked mutation branch;
// persisted physical receipt frames cannot be reused at their later revision.
func currentNativeSourceWarDate(s State, r *rules.RuntimeRules) (NativeSourceWarDate, error) {
	var out NativeSourceWarDate
	if s.NativeSourcePreflight || r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return out, ErrNativeSourceFrameUnavailable
	}
	if trace := s.AIObservationTrace; trace != nil && trace.nativeReplyDate != nil {
		return *trace.nativeReplyDate, validateNativeSourceDiplomaticDate(s, r, *trace.nativeReplyDate)
	}
	if err := validateNativeSourceTurn(s, r); err != nil {
		return out, err
	}
	p := s.NativeSourceTurn
	if p == nil || p.Events == nil || p.Events.Current == nil {
		return out, ErrNativeSourceFrameUnavailable
	}
	switch p.Stage {
	case NativeSourceStageCallback:
		if p.Events.Current.Callback == "" || p.Generation != p.Events.Current.CallbackFrameGeneration {
			return out, ErrNativeSourceFrameUnavailable
		}
	case NativeSourceStagePhysicalResolution, NativeSourceStagePhysicalOutcomes:
		if p.EnteredRevision != s.Revision || p.EnteredSequence != s.EventSequence {
			return out, ErrNativeSourceFrameUnavailable
		}
	default:
		return out, ErrNativeSourceFrameUnavailable
	}
	actor := p.Events.SelectedActor
	cursor, err := nativeParticipantCursorFor(s, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound < 1 {
		return out, ErrNativeSourceFrameUnavailable
	}
	return NativeSourceWarDate{Round: *cursor.SourceRound, SelectedActor: actor, EventSerial: p.Events.Current.Serial, FrameGeneration: p.Generation, Revision: s.Revision, Sequence: s.EventSequence}, nil
}
func recordNativeSourceWarBoundary(s *State, a, b string, before, after bool) error {
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil || before == after {
		return nil
	}
	at := nativeWarPairIndex(s.NativeDiplomacy.Wars, a, b)
	if at < 0 { // Neutral0 is deliberately outside the normal-country agreement matrix.
		pa, oka := playerByIDValue(*s, a)
		pb, okb := playerByIDValue(*s, b)
		if oka && okb && pa.NativeIndex != nil && pb.NativeIndex != nil && (*pa.NativeIndex == 0 || *pb.NativeIndex == 0) {
			return nil
		}
		return ErrNativeDiplomaticParticipantUnavailable
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if err := validateNativeDiplomaticWars(*s, r); err != nil {
		return err
	}
	date, err := currentNativeSourceWarDate(*s, r)
	if err != nil {
		return err
	}
	next := cloneNativeDiplomaticWars(s.NativeDiplomacy.Wars)
	if after {
		next.Pairs[at].Last = &NativeSourceWarInterval{Start: date}
	} else {
		if next.Pairs[at].Last == nil || next.Pairs[at].Last.End != nil {
			return fmt.Errorf("source peace lacks prior active interval")
		}
		next.Pairs[at].Last.End = &date
	}
	cache := *s.NativeDiplomacy
	cache.Wars = next
	s.NativeDiplomacy = &cache
	return nil
}
func nativeSourceWarDurationsAtRound(last *NativeSourceWarInterval, round int32, active bool) (int32, int32, error) {
	if round < 0 {
		return 0, 0, fmt.Errorf("negative source round")
	}
	if last == nil {
		if active {
			return 0, 0, ErrNativeDiplomaticParticipantUnavailable
		}
		return -1, -1, nil
	}
	if last.Start.Round < 0 || last.Start.Round > round {
		return 0, 0, fmt.Errorf("future source war start")
	}
	if active {
		if last.End != nil {
			return 0, 0, fmt.Errorf("active ended source war")
		}
		return 0, round - last.Start.Round, nil
	}
	if last.End == nil || last.End.Round < last.Start.Round || last.End.Round > round {
		return 0, 0, fmt.Errorf("invalid source war end")
	}
	return round - last.End.Round, -1, nil
}

// Prepared once per numeric callback, not a full rule/pair validation per peer.
// This private read-only projection is neither serialized nor execution authority.
type nativeSourceWarClock struct {
	round   int32
	history *NativeDiplomaticWarHistory
}

func prepareNativeSourceWarClock(s State, r *rules.RuntimeRules) (*nativeSourceWarClock, error) {
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil {
		return nil, nil
	}
	if err := validateNativeDiplomaticWars(s, r); err != nil {
		return nil, err
	}
	date, err := currentNativeSourceWarDate(s, r)
	if err != nil {
		return nil, err
	}
	return &nativeSourceWarClock{round: date.Round, history: s.NativeDiplomacy.Wars}, nil
}
func (clock *nativeSourceWarClock) durations(a, b string, active bool) (peace, war int32, known bool, err error) {
	if clock == nil {
		return 0, 0, false, nil
	}
	at := nativeWarPairIndex(clock.history, a, b)
	if at < 0 {
		return 0, 0, false, nil
	}
	peace, war, err = nativeSourceWarDurationsAtRound(clock.history.Pairs[at].Last, clock.round, active)
	return peace, war, err == nil, err
}

// Diplomat::FirstTurnOfWar6087 reads DeclareWar AgreementMatrix durations,
// not a boolean at-war flag, Phase.Turn, or an AI-memory war age. The shared
// history above is that actual declaration agreement chronology (C++1718), with
// known absent/ended=-1. Preserve the surprising source >1 early FALSE even if
// another agreement has duration1; do not narrow legitimate large ages to16bit.
func nativeSourceFirstWarDurations(durations []int32) bool {
	first := false
	for _, duration := range durations {
		if duration > 1 {
			return false
		}
		if duration == 1 {
			first = true
		}
	}
	return first
}
func nativeSourceFirstTurnOfWar(s State, actor string, r *rules.RuntimeRules) (bool, error) {
	cohort, err := nativeDiplomaticParticipantCohort(s, r)
	if err != nil {
		return false, err
	}
	var peers []string
	for _, peer := range cohort {
		if peer.ID != actor && peer.NativeIndex != nil && *peer.NativeIndex > 0 {
			peers = append(peers, peer.ID)
		}
	}
	if len(peers) == 0 {
		return false, nil
	}
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeDiplomaticWars(s, r); err != nil {
		return false, err
	}
	var clock *nativeSourceWarClock
	durations := make([]int32, 0, len(peers))
	for _, peer := range peers {
		at := nativeWarPairIndex(s.NativeDiplomacy.Wars, actor, peer)
		if at < 0 {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		last := s.NativeDiplomacy.Wars.Pairs[at].Last
		// GetAgreementDuration152 returns -1 BEFORE reading global round for
		// absent/ended agreements. Entry preflight has no active callback yet.
		if last == nil || last.End != nil {
			durations = append(durations, -1)
			continue
		}
		if clock == nil {
			clock, err = prepareNativeSourceWarClock(s, r)
			if err != nil {
				return false, err
			}
		}
		_, duration, known, err := clock.durations(actor, peer, playersAtWar(s, actor, peer))
		if err != nil {
			return false, err
		}
		if !known {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		if duration > 1 {
			return false, nil
		}
		durations = append(durations, duration)
	}
	return nativeSourceFirstWarDurations(durations), nil
}

// SourceDiplomaticWarDurations returns selected SOURCE-round own pair history.
// Missing legacy history remains independently unknown; no logical-year fallback.
func SourceDiplomaticWarDurations(s State, a, b string) (peace, war int32, known bool, err error) {
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil {
		return 0, 0, false, nil
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return 0, 0, false, err
	}
	clock, err := prepareNativeSourceWarClock(s, r)
	if err != nil {
		return 0, 0, false, err
	}
	return clock.durations(a, b, playersAtWar(s, a, b))
}
