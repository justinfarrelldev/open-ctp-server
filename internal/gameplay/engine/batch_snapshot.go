package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// BatchStateSnapshot owns both representations. A read normalizes fields
// (including invalid UTF-8) and must not be used to recreate storage bytes.
type BatchStateSnapshot struct {
	decodedFields batchDecodedFields // local producer only, not a validation or publication receipt
	workImages    []*batchWorkImage
	goalImages    []*batchGoalImage
	// Only the exact privately owned image that passed pure state validation.
	// A byte stream, slot index or successful decode alone is not this proof.
	validated        *State
	slotRecords      []*stateparts.SlotWire
	sorts            sortFields
	sections         map[string]*stateparts.Section
	publicationState *State
	published        *stateparts.World
	state            State
	locked           []byte
	fields           []stateparts.Section
	tiles            []Tile
	tileIndex        int
}

func DecodeBatchStateSnapshot(raw []byte) (*BatchStateSnapshot, error) {
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		return nil, err
	}
	return &BatchStateSnapshot{state: state, locked: bytes.Clone(raw)}, nil
}

// Encode one field with its original struct tag. In particular, encoding/json
// (not a zero-value heuristic) decides omission and invokes every field codec.
type batchField struct {
	index   int
	name    string
	wrapper reflect.Type
}

func (f batchField) encode(state reflect.Value) ([]byte, error) {
	one := reflect.New(f.wrapper).Elem()
	one.Field(0).Set(state.Field(f.index))
	return json.Marshal(one.Interface())
}

var batchFields = batchFieldsFor(reflect.TypeFor[State]())

func batchFieldsFor(typ reflect.Type) []batchField {
	var fields []batchField
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" || f.Anonymous || strings.ContainsAny(name, `"\`) {
			panic("unsupported canonical State field: " + f.Name)
		}
		fields = append(fields, batchField{i, name, reflect.StructOf([]reflect.StructField{{Name: f.Name, Type: f.Type, Tag: f.Tag}})})
	}
	return fields
}

func PrepareBatchStateSnapshot(state State) (*BatchStateSnapshot, error) {
	return prepareBatchStateSnapshot(state, nil)
}

func prepareBatchStateSnapshot(state State, journal *batchPassWireJournal) (*BatchStateSnapshot, error) {
	if err := validateCanonicalInput(state); err != nil {
		return nil, err
	}
	var publication *participantPublication
	if journal != nil {
		publication = journal.publication
	}
	input, inherited := publication.withoutInherited(state)
	tiles := publication.successorTiles(input.Tiles)
	if tiles != nil {
		input.Tiles = nil
	}
	normalized, err := batchStorageCopy(input)
	if err != nil {
		return nil, err
	}
	if tiles != nil {
		normalized.Tiles = tiles
	}
	publication.restoreInherited(&normalized, inherited)
	actor := NativeDiplomaticReplyActor(normalized)
	s := &BatchStateSnapshot{tiles: normalized.Tiles}
	if publication != nil {
		s.sections = make(map[string]*stateparts.Section)
	}
	v := reflect.ValueOf(normalized)
	for _, f := range batchFields {
		if sec, err := publication.field(f, v); err != nil {
			return nil, err
		} else if sec != nil {
			if sec.Name != "" {
				s.fields = append(s.fields, *sec)
				if sec.Field == nil {
					s.sections[f.name] = sec
				}
			}
			continue
		}
		if f.name == "native_source_turn" {
			if sec, ok, err := batchSchedulerSection(normalized.NativeSourceTurn, journal); err != nil {
				return nil, err
			} else if ok {
				s.fields = append(s.fields, sec)
				continue
			}
		}
		if f.name == "tiles" {
			s.tileIndex = len(s.fields)
			s.fields = append(s.fields, stateparts.Section{Name: "tiles"})
			continue
		}
		var raw []byte
		if f.name == "rules" && journal != nil {
			raw, err = journal.encodeRules(f, v)
		} else {
			raw, err = f.encode(v)
		}
		if err != nil {
			return nil, err
		}
		if len(raw) > 2 {
			s.fields = append(s.fields, stateparts.Section{Name: f.name, Field: raw[1 : len(raw)-1]})
		}
	}
	if actor != "" {
		raw, err := json.Marshal(actor)
		if err != nil {
			return nil, err
		}
		s.fields = append(s.fields, stateparts.Section{Name: "diplomatic_reply_actor", Field: append([]byte(`"diplomatic_reply_actor":`), raw...)})
	}
	if journal != nil {
		s.sorts = journal.sorts
	}
	// Storage preparation already cloned and sorted the complete tile field.
	// When the local copier would use the same packed clone, both private
	// snapshot representations can share it. ReadOwned still detaches it.
	// Keep the codec path for repaired text and the original empty/nil forms.
	localInput := input
	shareTiles := tiles != nil || len(state.Tiles) != 0 && canCloneTileBatch(state.Tiles)
	if shareTiles {
		localInput.Tiles = nil
	}
	s.state, err = s.copyLocalState(localInput, publication)
	if err != nil {
		return nil, err
	}
	publication.restoreInherited(&s.state, inherited)
	if shareTiles {
		s.state.Tiles = normalized.Tiles
	}
	if journal != nil {
		s.sealSlotRecords(journal.slotRecords, normalized.NativeSourceTurn)
	}
	// Local reads reproduce CloneCanonicalState(input); publication reads must
	// instead reproduce a decode of the normalized storage representation.
	s.publicationState = batchPublicationState(state, normalized, s.state, publication, s.sections)
	// validateCanonicalInput admitted the caller's world before either copy.
	// Validation reads slice elements, not backing capacity. Unlike a codec
	// or writer receipt this may survive a change in capacity, but never a
	// reordered member, repaired string, omission or signed zero.
	if publication != nil && sameValidationWorld(state, s.state) {
		s.validated = &s.state
		s.decodedFields = localBatchDecodedFields
	}
	return s, nil
}

func (s *BatchStateSnapshot) ReadOwned() (State, error) {
	if s == nil || s.locked == nil && s.fields == nil && s.published == nil {
		return State{}, errors.New("missing canonical batch snapshot")
	}
	return s.decodedFields.read(s.state)
}
func (s *BatchStateSnapshot) StorageWorld() (*stateparts.World, error) {
	return s.storageWorld(nil)
}

func (s *BatchStateSnapshot) storageWorld(base *BatchStateSnapshot) (*stateparts.World, error) {
	if s == nil || s.locked == nil && s.fields == nil && s.published == nil {
		return nil, errors.New("missing canonical batch snapshot")
	}
	if s.published != nil {
		world := *s.published
		return &world, nil
	}
	if s.locked != nil {
		return stateparts.ReadWorld(s.locked)
	}
	var prior *stateparts.World
	var unchanged func(int) bool
	if base != nil && base.published != nil && len(base.state.Tiles) == len(s.tiles) {
		prior = base.published
		// Both tile arrays are detached by cloneTileBatch during storage preparation,
		// and neither is exposed to gameplay. The guard compares all nested values.
		unchanged = func(i int) bool { return sameGuardTile(base.state.Tiles[i], s.tiles[i]) }
	}
	section, err := stateparts.EncodeTileSectionFrom(s.tiles, func(t *Tile) string { return t.ID }, prior, unchanged)
	if err != nil {
		return nil, err
	}
	fields := append([]stateparts.Section(nil), s.fields...)
	fields[s.tileIndex] = section
	return stateparts.EncodeWorldFrom(fields, prior), nil
}
func (s *BatchStateSnapshot) CanonicalJSON() ([]byte, error) {
	if s != nil && s.locked != nil {
		return bytes.Clone(s.locked), nil
	}
	w, e := s.StorageWorld()
	if e != nil {
		return nil, e
	}
	return w.Bytes(), nil
}

func batchSchedulerSection(turn *NativeSourceTurnState, journal *batchPassWireJournal) (stateparts.Section, bool, error) {
	if turn == nil || turn.Scheduler == nil || turn.Scheduler.Slots == nil {
		return stateparts.Section{}, false, nil
	}
	header, scheduler := *turn, *turn.Scheduler
	scheduler.Slots = nil
	header.Scheduler = &scheduler
	raw, err := json.Marshal(struct {
		Turn *NativeSourceTurnState `json:"native_source_turn"`
	}{&header})
	if err != nil {
		return stateparts.Section{}, false, err
	}
	slots := make([]stateparts.SlotWire, len(turn.Scheduler.Slots))
	if journal != nil && journal.publication != nil {
		journal.slotRecords = make([]*stateparts.SlotWire, len(slots))
	}
	for i := range slots {
		slots[i], err = journal.encodeStorageSlot(i, &turn.Scheduler.Slots[i])
		if err != nil {
			return stateparts.Section{}, false, err
		}
	}
	return stateparts.SchedulerSection(raw[1:len(raw)-1], slots)
}
