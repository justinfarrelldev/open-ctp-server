package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

const nativeGreetingBirthVersion = "ctp2-initial-greeting-birth-v1"

// Retained constructor observations, not a certificate or execution permission.
// Namespace pins belong to the enclosing NativeDiplomacy. Every row is enrolled
// only by the actual initial physical append, including separated/own/source0.
type NativeDiplomaticGreetingBirth struct {
	Version       string                           `json:"version"`
	SelectedActor string                           `json:"selected_actor"`
	Generation    uint64                           `json:"generation"`
	Turn          int                              `json:"turn"`
	Revision      int64                            `json:"revision"`
	Sequence      int64                            `json:"sequence"`
	Topology      nativeGreetingBirthTopology      `json:"topology"`
	Participants  []NativeGreetingBirthParticipant `json:"participants"`
	Units         []NativeGreetingUnitBirth        `json:"units"`
}
type nativeGreetingBirthTopology topology.Grid

func (v *nativeGreetingBirthTopology) UnmarshalJSON(raw []byte) error {
	type plain nativeGreetingBirthTopology
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = nativeGreetingBirthTopology(x)
	return topology.Grid(*v).Validate()
}

type NativeGreetingBirthParticipant struct {
	PlayerID     string `json:"player_id"`
	NationID     string `json:"nation_id"`
	NativeIndex  int    `json:"native_index"`
	IdentityHash string `json:"identity_hash"`
	Controller   string `json:"controller"`
	SourceRound  int32  `json:"source_round"`
}
type NativeGreetingUnitBirth struct {
	Ordinal        int                         `json:"ordinal"`
	OwnerOrdinal   int                         `json:"owner_ordinal"`
	UnitID         string                      `json:"unit_id"`
	OwnerID        string                      `json:"owner_id"`
	TypeID         string                      `json:"type_id"`
	TileID         string                      `json:"tile_id"`
	X              int                         `json:"x"`
	Y              int                         `json:"y"`
	ArmyID         string                      `json:"army_id"`
	BeforeVision   []NativeGreetingBirthVision `json:"before_vision"`
	BeforeContacts []uint32                    `json:"before_contacts"`
}
type NativeGreetingBirthVision struct {
	UnitID    string `json:"unit_id"`
	Direct    uint32 `json:"direct"`
	Temporary uint32 `json:"temporary"`
}

func (v *NativeDiplomaticGreetingBirth) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGreetingBirth
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	if x.Participants == nil || x.Units == nil || len(x.Participants) > 32 || len(x.Units) > 4096 {
		return fmt.Errorf("invalid greeting birth bounds")
	}
	*v = NativeDiplomaticGreetingBirth(x)
	return nil
}
func (v *NativeGreetingBirthParticipant) UnmarshalJSON(raw []byte) error {
	type plain NativeGreetingBirthParticipant
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeGreetingBirthParticipant(x)
	return nil
}
func (v *NativeGreetingUnitBirth) UnmarshalJSON(raw []byte) error {
	type plain NativeGreetingUnitBirth
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	if x.BeforeVision == nil || x.BeforeContacts == nil || len(x.BeforeVision) > 4096 || len(x.BeforeContacts) > 32 {
		return fmt.Errorf("invalid birth input bounds")
	}
	*v = NativeGreetingUnitBirth(x)
	return nil
}
func (v *NativeGreetingBirthVision) UnmarshalJSON(raw []byte) error {
	type plain NativeGreetingBirthVision
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeGreetingBirthVision(x)
	return nil
}
func cloneNativeDiplomaticGreetingBirth(v *NativeDiplomaticGreetingBirth) *NativeDiplomaticGreetingBirth {
	if v == nil {
		return nil
	}
	out := *v
	out.Participants = append([]NativeGreetingBirthParticipant{}, v.Participants...)
	out.Units = append([]NativeGreetingUnitBirth{}, v.Units...)
	for i := range out.Units {
		out.Units[i].BeforeVision = append([]NativeGreetingBirthVision{}, v.Units[i].BeforeVision...)
		out.Units[i].BeforeContacts = append([]uint32{}, v.Units[i].BeforeContacts...)
	}
	return &out
}
func nativeGreetingInitialFrontier(s State) bool {
	h := s.NativeSourceTurn
	return s.Revision == 0 && s.EventSequence == 0 && s.Phase.Turn == 1 && !s.NativeSourcePreflight && s.AIObservationTrace == nil && h != nil && h.Events == nil && h.Generation == 1 && h.Stage == NativeSourceStagePlayerBegin && h.EnteredRevision == 0 && h.EnteredSequence == 0
}
func constructNativeDiplomaticGreetingBirth(s State, r *rules.RuntimeRules) *NativeDiplomaticGreetingBirth {
	if !nativeGreetingInitialFrontier(s) || s.Topology == nil || s.NativePhysicalOrder == nil || s.NativeDiplomaticGenesis == nil || r.NativeUnitVision == nil || r.NativeArmyRosterVersion == "" || s.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	if _, _, known := nativeBirthGreetingRole(s, r); !known {
		return nil
	}
	for _, a := range s.NativePhysicalOrder.Actors {
		if len(a.UnitIDs) != 0 {
			return nil
		}
	}
	v := &NativeDiplomaticGreetingBirth{Version: nativeGreetingBirthVersion, SelectedActor: s.NativeSourceTurn.Actor, Generation: 1, Turn: 1, Topology: nativeGreetingBirthTopology(*s.Topology), Participants: []NativeGreetingBirthParticipant{}, Units: []NativeGreetingUnitBirth{}}
	for _, p := range s.NativeDiplomacy.Actors {
		player, known := playerByIDValue(s, p.PlayerID)
		if !known || player.NativeIndex == nil {
			return nil
		}
		var controller *string
		for _, g := range s.NativeDiplomaticGenesis.Entries {
			if g.PlayerID == p.PlayerID {
				controller = g.BirthController
			}
		}
		cursor, err := nativeParticipantCursorFor(s, p.PlayerID, r)
		if controller == nil || err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 || cursor.ContactedPlayers == nil || *cursor.ContactedPlayers != 0 {
			return nil
		}
		v.Participants = append(v.Participants, NativeGreetingBirthParticipant{PlayerID: p.PlayerID, NationID: p.NationID, NativeIndex: *player.NativeIndex, IdentityHash: p.NativeIdentityHash, Controller: *controller})
	}
	return v
}
func nativeGreetingBirthViewerMask(v *NativeDiplomaticGreetingBirth) uint32 {
	var mask uint32
	for _, p := range v.Participants {
		if p.NativeIndex >= 0 && p.NativeIndex < 32 {
			mask |= uint32(1) << uint(p.NativeIndex)
		}
	}
	return mask
}
func enrollNativeGreetingBirth(s *State, id string) error {
	v := s.NativeDiplomacy.GreetingBirth
	u, known := unitByID(*s, id)
	if !known || s.Topology == nil || nativeGreetingBirthTopology(*s.Topology) != v.Topology || len(v.Units) >= 4096 || len(s.Units) != len(v.Units)+1 {
		return fmt.Errorf("initial greeting birth prefix unavailable")
	}
	tile, known := tileByID(*s, u.TileID)
	if !known {
		return fmt.Errorf("initial birth tile unavailable")
	}
	row := NativeGreetingUnitBirth{Ordinal: len(v.Units), UnitID: id, OwnerID: u.OwnerID, TypeID: u.TypeID, TileID: u.TileID, X: tile.X, Y: tile.Y, BeforeVision: []NativeGreetingBirthVision{}, BeforeContacts: []uint32{}}
	mask := nativeGreetingBirthViewerMask(v)
	for _, old := range v.Units {
		if old.OwnerID == u.OwnerID {
			row.OwnerOrdinal++
		}
		prior, known := unitByID(*s, old.UnitID)
		if !known || prior.OwnerID != old.OwnerID || prior.TypeID != old.TypeID || prior.TileID != old.TileID || prior.NativeVision == nil {
			return fmt.Errorf("initial greeting enrollment lost original input")
		}
		position, known := tileByID(*s, prior.TileID)
		if !known || position.X != old.X || position.Y != old.Y {
			return fmt.Errorf("initial greeting birth geometry changed")
		}
		row.BeforeVision = append(row.BeforeVision, NativeGreetingBirthVision{UnitID: prior.ID, Direct: prior.NativeVision.Direct & mask, Temporary: prior.NativeVision.Temporary & mask})
	}
	for _, p := range v.Participants {
		n := nationForID(s, p.NationID)
		if n == nil || n.NativeParticipant == nil || n.NativeParticipant.ContactedPlayers == nil {
			return fmt.Errorf("initial greeting contact input unavailable")
		}
		row.BeforeContacts = append(row.BeforeContacts, *n.NativeParticipant.ContactedPlayers)
	}
	v.Units = append(v.Units, row)
	return nil
}

// The initial singleton ID uses fixed historical constructor inputs. Current
// mutation counters, surviving armies, command traces and census are irrelevant.
func nativeGreetingInitialArmyID(s State, b NativeGreetingUnitBirth) string {
	data := struct {
		Domain                                     string
		GameID                                     int64
		Rules, Catalog, Actor, Unit, Role, Command string
		Revision, Sequence                         int64
		Mutation, Occurrence                       uint64
	}{Domain: "ctp2-actual-army-object-v1", GameID: s.NativeDiplomacy.GameID, Rules: s.NativeDiplomacy.RulesHash, Catalog: s.NativeDiplomacy.CatalogHash, Actor: b.OwnerID, Unit: b.UnitID, Role: "unit-append:participant-append:" + strconv.Itoa(b.OwnerOrdinal)}
	raw, _ := json.Marshal(data)
	return nativeArmyIDPrefix + hashBytes(raw)
}
func nativeGreetingBirthObservationState(s State, v *NativeDiplomaticGreetingBirth) (State, string, bool, error) {
	if v.Version != nativeGreetingBirthVersion || v.Generation != 1 || v.Turn != 1 || v.Revision != 0 || v.Sequence != 0 || topology.Grid(v.Topology).Validate() != nil || v.Topology.Width > 32767 || v.Topology.Height > 32767 || v.Participants == nil || v.Units == nil || len(v.Participants) == 0 || len(v.Participants) > 32 || len(v.Units) > 4096 || s.NativeDiplomaticGenesis == nil {
		return State{}, "", false, fmt.Errorf("invalid initial greeting observations")
	}
	geometry := topology.Grid(v.Topology)
	h := State{Rules: s.Rules, Topology: &geometry}
	h.Phase.Turn = 1
	h.NativeSourceTurn = &NativeSourceTurnState{Actor: v.SelectedActor, Generation: 1, Stage: NativeSourceStagePlayerBegin}
	h.NativeDiplomacy = &NativeDiplomacyState{Actors: []NativeDiplomaticParticipant{}}
	h.NativePhysicalOrder = &NativePhysicalOrderState{Actors: []NativeActorUnitRoster{}}
	initialCount := 0
	for _, g := range s.NativeDiplomaticGenesis.Entries {
		if g.BirthTurn == 1 && g.BirthRevision == 0 && g.BirthSequence == 0 {
			initialCount++
		}
	}
	if initialCount != len(v.Participants) {
		return State{}, "", false, fmt.Errorf("incomplete initial participant cohort")
	}
	humans := 0
	visible := ""
	selected := false
	seen := map[string]bool{}
	for i, p := range v.Participants {
		if i > 0 && v.Participants[i-1].NativeIndex >= p.NativeIndex {
			return State{}, "", false, fmt.Errorf("reordered initial source cohort")
		}
		if seen[p.PlayerID] || p.NativeIndex < 0 || p.NativeIndex >= 32 || p.SourceRound != 0 {
			return State{}, "", false, fmt.Errorf("invalid initial role cohort")
		}
		seen[p.PlayerID] = true
		bound := false
		for _, g := range s.NativeDiplomaticGenesis.Entries {
			if g.PlayerID == p.PlayerID && g.NativeIdentityHash == p.IdentityHash && g.BirthTurn == 1 && g.BirthRevision == 0 && g.BirthSequence == 0 && g.BirthController != nil && *g.BirthController == p.Controller {
				bound = true
			}
		}
		current := nativeDiplomaticParticipantFor(&s, p.PlayerID)
		player, known := playerByIDValue(s, p.PlayerID)
		if !bound || current == nil || current.NativeIdentityHash != p.IdentityHash || current.NationID != p.NationID || !known || player.NativeIndex == nil || *player.NativeIndex != p.NativeIndex {
			return State{}, "", false, fmt.Errorf("initial constructor role/identity rebound")
		}
		if p.PlayerID == v.SelectedActor && p.NativeIndex == 1 {
			selected = true
		}
		if p.Controller == ControllerHuman {
			humans++
			visible = p.PlayerID
		} else if p.Controller != ControllerAI {
			return State{}, "", false, fmt.Errorf("invalid birth controller")
		}
		index := p.NativeIndex
		h.NativePhysicalOrder.Actors = append(h.NativePhysicalOrder.Actors, NativeActorUnitRoster{PlayerID: p.PlayerID, UnitIDs: []string{}})
		h.Players = append(h.Players, Player{ID: p.PlayerID, NationID: p.NationID, Controller: p.Controller, NativeIndex: &index})
		contacts := uint32(0)
		h.Nations = append(h.Nations, Nation{ID: p.NationID, NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &contacts}})
		peers := []string{}
		for _, q := range v.Participants {
			if q.PlayerID != p.PlayerID {
				peers = append(peers, q.PlayerID)
			}
		}
		h.NativeDiplomacy.Actors = append(h.NativeDiplomacy.Actors, NativeDiplomaticParticipant{PlayerID: p.PlayerID, NativeIdentityHash: p.IdentityHash, BirthTurn: 1, Greetings: newNativeDiplomaticGreetings(peers)})
	}
	sort.Slice(h.NativePhysicalOrder.Actors, func(i, j int) bool {
		return h.NativePhysicalOrder.Actors[i].PlayerID < h.NativePhysicalOrder.Actors[j].PlayerID
	})
	if !selected {
		return State{}, "", false, fmt.Errorf("initial selected clock rebound")
	}
	roleKnown := selected && (humans == 0 || humans == 1 && visible == v.SelectedActor)
	if humans == 0 {
		visible = ""
	}
	return h, visible, roleKnown, nil
}
func replayNativeGreetingBirth(s State, r *rules.RuntimeRules) (*NativeDiplomacyState, error) {
	v := s.NativeDiplomacy.GreetingBirth
	h, visible, roleKnown, err := nativeGreetingBirthObservationState(s, v)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	owners := map[string]int{}
	mask := nativeGreetingBirthViewerMask(v)
	for i, b := range v.Units {
		if b.Ordinal != i || b.OwnerOrdinal != owners[b.OwnerID] || seen[b.UnitID] || b.UnitID == "" || b.ArmyID != nativeGreetingInitialArmyID(s, b) || len(b.BeforeVision) != i || len(b.BeforeContacts) != len(v.Participants) {
			return nil, fmt.Errorf("invalid ordered initial birth enrollment")
		}
		owners[b.OwnerID]++
		seen[b.UnitID] = true
		owner, known := playerByIDValue(h, b.OwnerID)
		if !known {
			return nil, fmt.Errorf("initial birth owner missing")
		}
		for j, p := range v.Participants {
			if b.BeforeContacts[j] != *nationForID(&h, p.NationID).NativeParticipant.ContactedPlayers {
				return nil, fmt.Errorf("initial contact prefix mismatch")
			}
		}
		for j, u := range h.Units {
			if u.NativeVision == nil || b.BeforeVision[j] != (NativeGreetingBirthVision{UnitID: u.ID, Direct: u.NativeVision.Direct & mask, Temporary: u.NativeVision.Temporary & mask}) {
				return nil, fmt.Errorf("initial vision prefix mismatch")
			}
		}
		definition, known := r.Unit(b.TypeID)
		vision, observed := r.NativeUnitVision.Unit(b.TypeID)
		if !known || !observed || vision.CityOrTrader || definition.NativeBegin == nil || definition.NativeBegin.SourceSHA256 != r.NativeUnitVision.SourceSHA256 || definition.NativeBegin.SourceIndex != vision.SourceIndex || b.TileID == "" || b.X < 0 || b.Y < 0 || b.X >= v.Topology.Width || b.Y >= v.Topology.Height {
			return nil, fmt.Errorf("invalid original unit birth facts")
		}
		tile := Tile{ID: b.TileID, X: b.X, Y: b.Y}
		if old, known := tileByID(h, b.TileID); known {
			if old.X != b.X || old.Y != b.Y {
				return nil, fmt.Errorf("historical birth cell rebound")
			}
		} else {
			h.Tiles = append(h.Tiles, tile)
		}
		bit := uint32(1) << uint(*owner.NativeIndex)
		h.Units = append(h.Units, Unit{ID: b.UnitID, OwnerID: b.OwnerID, TypeID: b.TypeID, TileID: b.TileID, NativeVision: &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: bit, Temporary: bit, Ever: 1 | bit, Radar: bit}})
		born := &h.Units[len(h.Units)-1]
		foreign := false
		for _, u := range h.Units {
			foreign = foreign || u.OwnerID != born.OwnerID
		}
		if foreign && !calculateNativeForeignUnitDiscovery(&h, born, r, v.SelectedActor, visible, roleKnown) {
			return nil, fmt.Errorf("unsupported retained initial discovery")
		}
		n, known := physicalActorRow(h.NativePhysicalOrder, b.OwnerID)
		if !known {
			return nil, fmt.Errorf("initial owner roster missing")
		}
		h.NativePhysicalOrder.Actors[n].UnitIDs = append(h.NativePhysicalOrder.Actors[n].UnitIDs, b.UnitID)
	}
	return h.NativeDiplomacy, nil
}
func validateNativeGreetingBirth(s State, r *rules.RuntimeRules) error {
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.GreetingBirth == nil {
		return nil
	}
	if r == nil {
		var err error
		r, err = runtimeRulesForState(s)
		if err != nil {
			return err
		}
	}
	if r == nil || r.NativeUnitVision == nil || rules.ValidateNativeUnitVision(r.NativeUnitVision) != nil || r.NativeArmyRosterVersion == "" || r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || r.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion {
		return fmt.Errorf("initial greeting observations lack pinned producer rules")
	}
	expected, err := replayNativeGreetingBirth(s, r)
	if err != nil {
		return err
	}
	v := s.NativeDiplomacy.GreetingBirth
	// The actual startup army constructor retains independent observations
	// outside replaceable Work. A later unjoined physical transition can make
	// current matching UNKNOWN without erasing a genuine past greeting.
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return fmt.Errorf("initial squad evidence missing")
	}
	if err := validateNativeSourceInitialSquadBirths(s, r); err != nil {
		return err
	}
	adjacent := make(map[string]string)
	ordered := make(map[string][]string)
	for _, p := range v.Participants {
		if p.NativeIndex >= len(s.NativeSourceTurn.Scheduler.Slots) {
			return fmt.Errorf("initial squad slot missing")
		}
		archive := s.NativeSourceTurn.Scheduler.Slots[p.NativeIndex].InitialSquadBirths
		if archive == nil {
			return fmt.Errorf("initial squad archive unknown")
		}
		for _, birth := range archive.Births {
			if birth.NativeIdentityHash != p.IdentityHash {
				return fmt.Errorf("initial squad constructor rebound")
			}
			adjacent[birth.ArmyID] = p.PlayerID
			ordered[p.PlayerID] = append(ordered[p.PlayerID], birth.ArmyID)
		}
	}
	if len(adjacent) != len(v.Units) {
		return fmt.Errorf("incomplete initial birth/squad coverage")
	}
	for _, birth := range v.Units {
		ownerBirths := ordered[birth.OwnerID]
		if adjacent[birth.ArmyID] != birth.OwnerID || birth.OwnerOrdinal >= len(ownerBirths) || ownerBirths[birth.OwnerOrdinal] != birth.ArmyID {
			return fmt.Errorf("initial singleton birth order unbound")
		}
	}
	for _, row := range s.NativeDiplomacy.Actors {
		if err := validateNativeGreetingExpectedRow(row, expected); err != nil {
			return err
		}
	}
	return nil
}
func validateNativeGreetingExpectedRow(row NativeDiplomaticParticipant, expected *NativeDiplomacyState) error {
	if row.Greetings == nil {
		return nil
	}
	want := nativeDiplomaticParticipantFor(&State{NativeDiplomacy: expected}, row.PlayerID)
	for _, peer := range row.Greetings.Peers {
		var stamp *NativeDiplomaticGreetingStamp
		if want != nil {
			for _, p := range want.Greetings.Peers {
				if p.PlayerID == peer.PlayerID {
					stamp = p.Stamp
				}
			}
		}
		if !reflect.DeepEqual(peer.Stamp, stamp) {
			return fmt.Errorf("greeting does not match retained initial producer")
		}
	}
	return nil
}
