package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func physicalQueueAdvertisementEnabled(p Projection) bool {
	return p.Rules != nil && p.Rules.PhysicalQueueAdvertisementVersion == rules.OriginalPhysicalQueueAdvertisementVersion
}

// CommandPhysicalSubjectKeys returns closed ACTING references of ordinary
// bodies (unit:/army: keys), not ownership, eligibility, or mechanical success. An ignored unit_id on
// research/management is not an actor; a foreign defender/city is not controlled.
// This quotes no future position/MP/capacity or historical/queued success.
func CommandPhysicalSubjectKeys(kind string, raw json.RawMessage) ([]string, bool) {
	fields, known := queueObject(raw)
	if !known {
		return nil, false
	}
	switch kind {
	case engine.CommandNoop, engine.CommandSetWar, engine.CommandEstablishContact, engine.CommandCancelResearchStop, engine.CommandProposeAgreement, engine.CommandRespondAgreement, engine.CommandSetGovernment, engine.CommandSetScienceRate, engine.CommandSetPublicWorksRate, engine.CommandSetSocialPolicy, engine.CommandSetReadiness, engine.CommandRenameCity, engine.CommandDisbandCity, engine.CommandQueueProduction, engine.CommandCancelProduction, engine.CommandEditProduction, engine.CommandRushBuy, engine.CommandSetSpecialists, engine.CommandCreateTradeRoute, engine.CommandSetResearch, engine.CommandSetResearchGoal, engine.CommandSetResearchObjectGoal, engine.CommandSetGovernor, engine.CommandCancelTerraform:
		return []string{}, true
	case engine.CommandCancelMovementOrder:
		var id string
		if json.Unmarshal(fields["unit_id"], &id) != nil || id == "" {
			return nil, false
		}
		return []string{"unit:" + id}, true
	case engine.CommandBuildImprovement:
		// The SAME ordinary handler also admits public-works-only requests, which
		// have no physical subject. An ignored metadata key never creates one.
		if value, present := fields["unit_id"]; !present {
			return []string{}, true
		} else {
			var id string
			if json.Unmarshal(value, &id) != nil {
				return nil, false
			}
			if id == "" {
				return []string{}, true
			}
		}
	}
	_, subjects, err := engine.NormalizePhysicalCommandRequest(kind, raw)
	if err != nil {
		return nil, false
	}
	keys := make([]string, 0, len(subjects.UnitIDs)+len(subjects.ArmyIDs))
	for _, id := range subjects.UnitIDs {
		keys = append(keys, "unit:"+id)
	}
	for _, id := range subjects.ArmyIDs {
		keys = append(keys, "army:"+id)
	}
	return keys, true
}

// Case-insensitive duplicate acting spellings are ambiguous. The engine's
// legacy permissive decoding remains unchanged; extra advertisements fail shut.
func queueObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, false
		}
		key, ok := token.(string)
		if !ok {
			return nil, false
		}
		key = strings.ToLower(key)
		if _, duplicate := out[key]; duplicate {
			return nil, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		out[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, false
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, false
	}
	return out, true
}
func independentQueuedUnitActions(ctx context.Context, state engine.State, p Projection, actor string, prepared ...*engine.Inspector) []ActionProjection {
	if ctx == nil || ctx.Err() != nil || !physicalQueueAdvertisementEnabled(p) {
		return nil
	}
	// Union actual owned physical membership and current queued group/transport
	// aliases. No private work/reservation authority or foreign queue is consulted.
	parent := map[string]string{}
	var root func(string) string
	root = func(key string) string {
		value, ok := parent[key]
		if !ok {
			parent[key] = key
			return key
		}
		for value != parent[value] {
			parent[value] = parent[parent[value]]
			value = parent[value]
		}
		parent[key] = value
		return value
	}
	join := func(a, b string) {
		ra, rb := root(a), root(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	owned := map[string]bool{}
	for _, unit := range p.Units {
		if ctx.Err() != nil {
			return nil
		}
		if unit.OwnerID != actor {
			continue
		}
		if unit.ID == "" || owned[unit.ID] {
			return nil
		}
		owned[unit.ID] = true
		root("unit:" + unit.ID)
	}
	for _, unit := range p.Units {
		if unit.OwnerID != actor {
			continue
		}
		if ctx.Err() != nil {
			return nil
		}
		if unit.ArmyID != "" {
			join("unit:"+unit.ID, "army:"+unit.ArmyID)
		}
		if unit.TransportID != "" {
			if !owned[unit.TransportID] {
				return nil
			}
			join("unit:"+unit.ID, "unit:"+unit.TransportID)
		}
	}
	used := []string{}
	seen := map[string]bool{}
	count := 0
	remaining := engine.MaxOwnCommandQueueBytes
	for _, queued := range state.Policy.Queue {
		if ctx.Err() != nil {
			return nil
		}
		if queued.ActorID != actor {
			continue
		} // filter BEFORE decoding any payload
		count++
		if len(queued.Payload) > remaining {
			return nil
		}
		remaining -= len(queued.Payload)
		if queued.CommandID == "" || seen[queued.CommandID] {
			return nil
		}
		seen[queued.CommandID] = true
		if _, known := queueObject(queued.Payload); !known {
			return nil
		}
		var command engine.Command
		if json.Unmarshal(queued.Payload, &command) != nil || command.SchemaVersion != engine.CommandSchemaV1 || command.ID != queued.CommandID || command.ActorPlayerID != actor || command.AI != nil {
			return nil
		}
		refs, known := CommandPhysicalSubjectKeys(command.Type, command.Payload)
		if !known {
			return nil
		}
		for i, ref := range refs {
			root(ref)
			if i > 0 {
				join(refs[0], ref)
			}
			used = append(used, ref)
		}
	}
	if count == 0 {
		return nil
	}
	blocked := map[string]bool{}
	for _, ref := range used {
		blocked[root(ref)] = true
	}
	// Retain ordinary target visibility/readiness/fuel/ability producers intact.
	// Filter every acting reference, including the destination transport/group.
	actions := unitActions(p, actor, prepared...)
	out := actions[:0]
	for _, a := range actions {
		if ctx.Err() != nil {
			return nil
		}
		refs, known := CommandPhysicalSubjectKeys(a.Command, a.Payload)
		if !known {
			return nil
		}
		free := true
		for _, ref := range refs {
			if blocked[root(ref)] {
				free = false
				break
			}
		}
		if free {
			out = append(out, a)
		}
	}
	return out
}
