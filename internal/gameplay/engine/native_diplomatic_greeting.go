package engine

import (
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticGreetingsVersion = "ctp2-source-birth-greetings-v1"
const nativeGreetingEquivalentGroup = "colocated-identical-vision-group-v1"

// Missing history is UNKNOWN. Only genuine construction creates known never
// slots. These records are historical data, never callback/body authority.
type NativeDiplomaticGreetings struct {
	Version string                         `json:"version"`
	Peers   []NativeDiplomaticGreetingPeer `json:"peers"`
}
type NativeDiplomaticGreetingPeer struct {
	PlayerID string                         `json:"player_id"`
	Stamp    *NativeDiplomaticGreetingStamp `json:"stamp,omitempty"`
}
type NativeDiplomaticGreetingStamp struct {
	Sender               string   `json:"sender"`
	Recipient            string   `json:"recipient"`
	SelectedActor        string   `json:"selected_actor"`
	SelectedIdentityHash string   `json:"selected_identity_hash"`
	VisibleActor         string   `json:"visible_actor"`
	SelectedRound        int32    `json:"selected_round"`
	Producer             string   `json:"producer"`
	FrameGeneration      uint64   `json:"frame_generation"`
	Revision             int64    `json:"revision"`
	Sequence             int64    `json:"sequence"`
	BornUnitID           string   `json:"born_unit_id"`
	BornOwner            string   `json:"born_owner"`
	CounterpartOwner     string   `json:"counterpart_owner"`
	CounterpartUnits     []string `json:"counterpart_units"`
	BornTypeID           string   `json:"born_type_id"`
	BornTileID           string   `json:"born_tile_id"`
	CounterpartTypeID    string   `json:"counterpart_type_id"`
	CounterpartTileID    string   `json:"counterpart_tile_id"`
	// Only the born owner's relevant viewer conditions are part of this
	// equivalence witness. Other viewers may differ between group members.
	CounterpartDirect    uint32 `json:"counterpart_direct"`
	CounterpartTemporary uint32 `json:"counterpart_temporary"`
	CompletedDirection   string `json:"completed_direction"`
}

func (p *NativeDiplomaticGreetings) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGreetings
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	if v.Version != nativeDiplomaticGreetingsVersion || v.Peers == nil || len(v.Peers) >= rules.OriginalMaxPlayers {
		return fmt.Errorf("invalid greeting history")
	}
	*p = NativeDiplomaticGreetings(v)
	return nil
}
func (p *NativeDiplomaticGreetingPeer) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGreetingPeer
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticGreetingPeer(v)
	return nil
}
func (p *NativeDiplomaticGreetingStamp) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGreetingStamp
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticGreetingStamp(v)
	return nil
}
func newNativeDiplomaticGreetings(peers []string) *NativeDiplomaticGreetings {
	g := &NativeDiplomaticGreetings{Version: nativeDiplomaticGreetingsVersion, Peers: []NativeDiplomaticGreetingPeer{}}
	for _, id := range peers {
		g.Peers = append(g.Peers, NativeDiplomaticGreetingPeer{PlayerID: id})
	}
	return g
}
func cloneNativeDiplomaticGreetings(g *NativeDiplomaticGreetings) *NativeDiplomaticGreetings {
	if g == nil {
		return nil
	}
	out := *g
	out.Peers = append([]NativeDiplomaticGreetingPeer{}, g.Peers...)
	for i := range out.Peers {
		if g.Peers[i].Stamp != nil {
			v := *g.Peers[i].Stamp
			v.CounterpartUnits = append([]string{}, v.CounterpartUnits...)
			out.Peers[i].Stamp = &v
		}
	}
	return &out
}
func validateNativeDiplomaticGreetings(s State, row NativeDiplomaticParticipant) error {
	if err := validateNativeDiplomaticGreetingShape(s, row); err != nil {
		return err
	}
	if row.Greetings == nil || s.NativeDiplomacy == nil || s.NativeDiplomacy.GreetingBirth == nil {
		return nil
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return err
	}
	if err := validateNativeGreetingBirth(s, r); err != nil {
		return err
	}
	expected, err := replayNativeGreetingBirth(s, r)
	if err != nil {
		return err
	}
	return validateNativeGreetingExpectedRow(row, expected)
}
func validateNativeDiplomaticGreetingShape(s State, row NativeDiplomaticParticipant) error {
	g := row.Greetings
	if g == nil {
		return nil
	}
	if g.Version != nativeDiplomaticGreetingsVersion || g.Peers == nil || len(g.Peers) != len(row.Core.Peers) {
		return fmt.Errorf("unbound greeting cohort")
	}
	for i, peer := range g.Peers {
		if peer.PlayerID != row.Core.Peers[i].PlayerID {
			return fmt.Errorf("reordered greeting peers")
		}
		v := peer.Stamp
		if v == nil {
			continue
		}
		if s.NativeDiplomacy == nil || s.NativeDiplomacy.GreetingBirth == nil {
			return fmt.Errorf("greeting historical producer unavailable")
		}
		selected := nativeDiplomaticParticipantFor(&s, v.SelectedActor)
		selectedPlayer, selectedKnown := playerByIDValue(s, v.SelectedActor)
		senderPlayer, senderKnown := playerByIDValue(s, v.Sender)
		recipientPlayer, recipientKnown := playerByIDValue(s, v.Recipient)
		if !selectedKnown || selectedPlayer.NativeIndex == nil || *selectedPlayer.NativeIndex != 1 || !senderKnown || senderPlayer.NativeIndex == nil || *senderPlayer.NativeIndex == 0 || !recipientKnown || recipientPlayer.NativeIndex == nil || *recipientPlayer.NativeIndex == 0 || v.BornTypeID == "" || v.BornTileID == "" || v.CounterpartTypeID == "" || v.CounterpartTileID == "" || v.Sender != row.PlayerID || v.Recipient != peer.PlayerID || v.Sender == v.Recipient || v.SelectedActor != v.VisibleActor || v.VisibleActor != v.Recipient || selected == nil || selected.NativeIdentityHash != v.SelectedIdentityHash || selected.BirthTurn != 1 || selected.BirthRevision != 0 || selected.BirthSequence != 0 || row.BirthTurn != 1 || row.BirthRevision != 0 || row.BirthSequence != 0 || v.SelectedRound != 0 || v.Producer != nativeGreetingEquivalentGroup || v.FrameGeneration != 1 || v.Revision != 0 || v.Sequence != 0 || v.BornUnitID == "" || v.BornOwner == v.CounterpartOwner || (v.BornOwner != v.Sender && v.BornOwner != v.Recipient) || (v.CounterpartOwner != v.Sender && v.CounterpartOwner != v.Recipient) || (v.CompletedDirection != "born-owner" && v.CompletedDirection != "counterpart-owner") || len(v.CounterpartUnits) == 0 || len(v.CounterpartUnits) > 4096 || !sort.StringsAreSorted(v.CounterpartUnits) {
			return fmt.Errorf("unbound constructor greeting stamp")
		}
		for j, id := range v.CounterpartUnits {
			if id == "" || id == v.BornUnitID || j > 0 && id == v.CounterpartUnits[j-1] {
				return fmt.Errorf("invalid greeting witness group")
			}
		}
	}
	return nil
}

// SelItem's fresh non-network headless default has on-screen=-1 and visible
// player=current. This slice admits only its unique initial selected human.
// No network/display or arbitrary visible-player override is modeled here.
func nativeBirthGreetingRole(s State, r *rules.RuntimeRules) (string, string, bool) {
	h := s.NativeSourceTurn
	if s.NativeSourcePreflight || h == nil || h.Events != nil || h.Generation != 1 || h.Stage != NativeSourceStagePlayerBegin || h.EnteredRevision != 0 || h.EnteredSequence != 0 || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 {
		return "", "", false
	}
	humans := 0
	for _, p := range s.Players {
		if p.Controller == ControllerHuman {
			humans++
			if p.ID != h.Actor {
				return "", "", false
			}
		}
		c, err := nativeParticipantCursorFor(s, p.ID, r)
		if err != nil || c.SourceRound == nil || *c.SourceRound != 0 {
			return "", "", false
		}
	}
	selected, ok := playerByIDValue(s, h.Actor)
	if !ok || selected.NativeIndex == nil || *selected.NativeIndex != 1 || (humans != 0 && humans != 1) {
		return "", "", false
	}
	if humans == 0 {
		return h.Actor, "", true
	}
	return h.Actor, h.Actor, true
}

func stageNativeBirthContact(s *State, contacts map[string]uint32, from, to string, born *Unit, counterpartUnit *Unit, group []string, completed, selected, visible string) bool {
	a, ok := playerByIDValue(*s, from)
	b, other := playerByIDValue(*s, to)
	if !ok || !other || a.NativeIndex == nil || b.NativeIndex == nil {
		return false
	}
	bit := uint32(1) << uint(*b.NativeIndex)
	if contacts[from]&bit != 0 {
		return true
	}
	contacts[from] |= bit // Player::ContactMade sets one bit before reciprocal logic.
	if *a.NativeIndex == 0 || *b.NativeIndex == 0 || contacts[to]&(uint32(1)<<uint(*a.NativeIndex)) == 0 || visible == "" {
		return true
	}
	sender, recipient := from, to
	if visible == from {
		sender, recipient = to, from
	} else if visible != to {
		return true
	}
	row := nativeDiplomaticParticipantFor(s, sender)
	clock := nativeDiplomaticParticipantFor(s, selected)
	if row == nil || row.Greetings == nil || clock == nil {
		return false
	}
	for i := range row.Greetings.Peers {
		p := &row.Greetings.Peers[i]
		if p.PlayerID != recipient {
			continue
		}
		if p.Stamp != nil {
			return false
		}
		counterpart := to
		viewer := uint32(1) << uint(*a.NativeIndex)
		if born.OwnerID == to {
			counterpart = from
			viewer = uint32(1) << uint(*b.NativeIndex)
		}
		p.Stamp = &NativeDiplomaticGreetingStamp{Sender: sender, Recipient: recipient, SelectedActor: selected, SelectedIdentityHash: clock.NativeIdentityHash, VisibleActor: visible, Producer: nativeGreetingEquivalentGroup, FrameGeneration: 1, BornUnitID: born.ID, BornOwner: born.OwnerID, CounterpartOwner: counterpart, CounterpartUnits: append([]string{}, group...), CompletedDirection: completed, BornTypeID: born.TypeID, BornTileID: born.TileID, CounterpartTypeID: counterpartUnit.TypeID, CounterpartTileID: counterpartUnit.TileID, CounterpartDirect: counterpartUnit.NativeVision.Direct & viewer, CounterpartTemporary: counterpartUnit.NativeVision.Temporary & viewer}
		// Diplomat::SendGreeting stamps BEFORE the war presentation early return.
		// The retail popup is presentation, not a queued source execution callback.
		return true
	}
	return false
}
