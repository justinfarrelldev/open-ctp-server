package rules

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

const OriginalOrderSchemaVersion = "ctp2-2003-order-schema-v1"
const MaxOriginalOrders = 1 << 16

// Separate from the six AI-schema digest: older admitted AI catalog hashes do
// not silently change when public execution-order metadata becomes available.
//
//go:embed data/original-orders/order.cdb
var originalOrderSchemaBytes []byte
var originalOrderSchemaState struct {
	once   sync.Once
	schema aiRecordSchema
	hash   string
	err    error
}

func originalOrderSchema() (aiRecordSchema, string, error) {
	originalOrderSchemaState.once.Do(func() {
		sum := sha256.Sum256(originalOrderSchemaBytes)
		originalOrderSchemaState.hash = hex.EncodeToString(sum[:])
		tokens, err := lexOriginalAI("order.cdb", originalOrderSchemaBytes)
		if err != nil {
			originalOrderSchemaState.err = err
			return
		}
		p := aiTokenParser{file: "order.cdb", tokens: tokens}
		kind, err := p.identifier()
		if err != nil || kind != "Order" {
			originalOrderSchemaState.err = fmt.Errorf("original order schema header invalid")
			return
		}
		if err = p.expect("{"); err != nil {
			originalOrderSchemaState.err = err
			return
		}
		fields, err := p.schemaFields(make(map[string][]aiSchemaField))
		if err != nil {
			originalOrderSchemaState.err = err
			return
		}
		if !p.done() {
			originalOrderSchemaState.err = fmt.Errorf("trailing original order schema")
			return
		}
		originalOrderSchemaState.schema = aiRecordSchema{Name: kind, Fields: fields}
	})
	return originalOrderSchemaState.schema, originalOrderSchemaState.hash, originalOrderSchemaState.err
}

type OriginalOrderCatalog struct {
	SchemaVersion string            `json:"schema_version"`
	SchemaSHA256  string            `json:"schema_sha256"`
	SourceSHA256  string            `json:"source_sha256"`
	Records       []RetailRawRecord `json:"records"`
}

// RuntimeOrderDefinition contains public execution policy fields, not raw UI or
// foreign gameplay state. Range preserves source optional presence versus zero.
type RuntimeOrderDefinition struct {
	ID            string   `json:"id"`
	SourceIndex   int      `json:"source_index"`
	Gold          int      `json:"gold"`
	Move          int      `json:"move"`
	EventName     string   `json:"event_name"`
	TargetPretest []string `json:"target_pretest,omitempty"`
	UnitPretest   []string `json:"unit_pretest,omitempty"`
	Range         *int     `json:"range,omitempty"`
	IsTeleport    bool     `json:"is_teleport,omitempty"`
	IsTarget      bool     `json:"is_target,omitempty"`
	GLHidden      bool     `json:"gl_hidden,omitempty"`
}

func CompileOriginalOrders(data []byte) (OriginalOrderCatalog, error) {
	schema, hash, err := originalOrderSchema()
	if err != nil {
		return OriginalOrderCatalog{}, err
	}
	tokens, err := lexOriginalAI("Orders.txt", data)
	if err != nil {
		return OriginalOrderCatalog{}, err
	}
	p := aiTokenParser{file: "Orders.txt", tokens: tokens}
	count, err := p.recordCount()
	if err != nil {
		return OriginalOrderCatalog{}, err
	}
	if count > MaxOriginalOrders {
		return OriginalOrderCatalog{}, fmt.Errorf("original order record count exceeds limit")
	}
	source := sha256.Sum256(data)
	catalog := OriginalOrderCatalog{SchemaVersion: OriginalOrderSchemaVersion, SchemaSHA256: hash, SourceSHA256: hex.EncodeToString(source[:])}
	for !p.done() {
		if len(catalog.Records) >= MaxOriginalOrders {
			return OriginalOrderCatalog{}, fmt.Errorf("original order count exceeds limit")
		}
		id, err := p.identifier()
		if err != nil {
			return OriginalOrderCatalog{}, err
		}
		if err = p.expect("{"); err != nil {
			return OriginalOrderCatalog{}, err
		}
		fields, err := p.dataFields(schema.Fields)
		if err != nil {
			return OriginalOrderCatalog{}, err
		}
		catalog.Records = append(catalog.Records, RetailRawRecord{Kind: "Order", ID: id, Fields: fields})
	}
	if count >= 0 && count != len(catalog.Records) {
		return OriginalOrderCatalog{}, fmt.Errorf("original order record count mismatch")
	}
	if _, err := ProjectOriginalOrders(catalog); err != nil {
		return OriginalOrderCatalog{}, err
	}
	return catalog, nil
}

// ProjectOriginalOrders revalidates owned typed input before projecting source
// defaults/flags. Icon identity syntax is checked, but UI icon authenticity and
// localization files are not AI authority or certified reference closure here.
func ProjectOriginalOrders(catalog OriginalOrderCatalog) ([]RuntimeOrderDefinition, error) {
	schema, hash, err := originalOrderSchema()
	if err != nil {
		return nil, err
	}
	if catalog.SchemaVersion != OriginalOrderSchemaVersion || catalog.SchemaSHA256 != hash || !validOriginalOrderHash(catalog.SourceSHA256) || len(catalog.Records) == 0 || len(catalog.Records) > MaxOriginalOrders {
		return nil, fmt.Errorf("invalid original order catalog envelope")
	}
	result := make([]RuntimeOrderDefinition, 0, len(catalog.Records))
	seen := make(map[string]bool, len(catalog.Records))
	for index, record := range catalog.Records {
		id := strings.ToLower(record.ID)
		if record.Kind != "Order" || !validAIName(record.ID) || !strings.HasPrefix(strings.ToUpper(record.ID), "ORDER_") || seen[id] {
			return nil, fmt.Errorf("invalid/duplicate original order identity")
		}
		seen[id] = true
		icons := make(map[string]bool)
		for _, field := range record.Fields {
			if field.Key == "DefaultIcon" && len(field.Values) == 1 {
				icons[strings.ToLower(field.Values[0])] = true
			}
		}
		if err := validateOriginalAIFields(record.Fields, schema.Fields, map[string]map[string]bool{"Icon": icons}); err != nil {
			return nil, fmt.Errorf("order %s: %w", record.ID, err)
		}
		order := RuntimeOrderDefinition{ID: record.ID, SourceIndex: index}
		targetSeen := make(map[string]bool)
		for _, field := range record.Fields {
			switch field.Key {
			case "Gold", "Move", "Range":
				value, err := strconv.ParseInt(field.Values[0], 10, 32)
				if err != nil || value < 0 {
					return nil, fmt.Errorf("negative/invalid original order coefficient %s", field.Key)
				}
				number := int(value)
				switch field.Key {
				case "Gold":
					order.Gold = number
				case "Move":
					order.Move = number
				case "Range":
					order.Range = &number
				}
			case "EventName":
				order.EventName = field.Values[0]
			case "TargetPretest":
				if !targetSeen[field.Values[0]] {
					order.TargetPretest = append(order.TargetPretest, field.Values[0])
					targetSeen[field.Values[0]] = true
				}
			case "IsTeleport":
				order.IsTeleport = true
			case "IsTarget":
				order.IsTarget = true
			case "GLHidden":
				order.GLHidden = true
			default:
				if strings.HasPrefix(field.Key, "UnitPretest_") {
					order.UnitPretest = append(order.UnitPretest, strings.TrimPrefix(field.Key, "UnitPretest_"))
				}
			}
		}
		result = append(result, order)
	}
	return result, nil
}
func validOriginalOrderHash(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
