package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeGameplayResultVersion = "ctp2-source-native-result-v1"
const BoardingGameplayResultVersion = "ctp2-army-boarding-result-v1"
const OwnerProductionGameplayResultVersion = "ctp2-owner-production-result-v1"

func exactGameplayResultFormat(format string) bool {
	return format == NativeGameplayResultVersion || format == BoardingGameplayResultVersion || format == OwnerProductionGameplayResultVersion
}

func resultFormatForCommand(state engine.State, request CommandRequest, priorQueue []engine.TurnPolicyCommand) (string, error) {
	format, err := rulesResultFormatForState(state)
	if err != nil || format != "" {
		return format, err
	}
	boarding := func(kind string, raw json.RawMessage) bool {
		if kind != engine.CommandEmbark {
			return false
		}
		var payload struct {
			Version string `json:"boarding_version"`
		}
		return json.Unmarshal(raw, &payload) == nil && payload.Version == engine.ArmyBoardingVersion
	}
	if boarding(request.Type, request.Payload) {
		return BoardingGameplayResultVersion, nil
	}
	for _, queue := range [][]engine.TurnPolicyCommand{priorQueue, state.Policy.Queue} {
		for _, entry := range queue {
			var command engine.Command
			if entry.Kind == "action" && json.Unmarshal(entry.Payload, &command) == nil && boarding(command.Type, command.Payload) {
				return BoardingGameplayResultVersion, nil
			}
		}
	}
	return "", nil
}

// Bound the NEW profile before persistence. Legacy receipt limits/bytes are not
// changed. Full native huge-map acceptance must remain within this explicit cap.
const MaxNativeReceiptBytes = 64 << 20
const maxNativeStoredReceiptBytes = (MaxNativeReceiptBytes+2)/3*4 + 256

type nativeStoredReceipt struct {
	ResultFormat string `json:"result_format"`
	ResultBytes  string `json:"result_bytes"`
}

func rulesResultFormatForState(state engine.State) (string, error) {
	if len(state.Rules.Definitions) == 0 {
		return "", nil
	}
	var declared struct {
		NativeController json.RawMessage `json:"native_controller"`
		ProductionTiming json.RawMessage `json:"production_timing_version"`
	}
	if err := json.Unmarshal(state.Rules.Definitions, &declared); err != nil {
		return "", err
	}
	if len(declared.ProductionTiming) != 0 {
		version, err := rules.ProductionTimingVersion(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return "", err
		}
		if version == rules.OwnerProductionCadenceVersion {
			return OwnerProductionGameplayResultVersion, nil
		}
	}
	if len(declared.NativeController) == 0 {
		return "", nil
	}
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return "", err
	}
	if runtime.NativeController != nil && runtime.NativeController.Version == rules.NativeParticipantLifecycleVersion {
		return NativeGameplayResultVersion, nil
	}
	return "", nil
}

// Form the typed public Result exactly ONCE. No generic float64 decoding touches
// int64 frontiers or opaque raw projection/action/evidence bytes. Native JSONB
// stores an opaque base64 copy, as private work does, rather than re-encoding any
// nested source/body number on replay. The envelope is storage-only, not a wire
// response or authority token. Legacy public and storage bytes stay identical.
func encodeStoredResult(result Result) (public, stored []byte, err error) {
	if result.ResultFormat != "" && !exactGameplayResultFormat(result.ResultFormat) {
		return nil, nil, fmt.Errorf("unsupported native result format")
	}
	public, err = json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	if result.ResultFormat == "" {
		return public, public, nil
	}
	if len(public) > MaxNativeReceiptBytes {
		return nil, nil, fmt.Errorf("native public result exceeds supported receipt bound")
	}
	if _, err := decodeNativePublicResult(public); err != nil {
		return nil, nil, err
	}
	stored, err = json.Marshal(nativeStoredReceipt{ResultFormat: result.ResultFormat, ResultBytes: base64.StdEncoding.EncodeToString(public)})
	return public, stored, err
}

// Detect an explicit selected format without changing any legacy result bytes.
// Unsupported case aliases/marker-only/raw-public ambiguities fail closed.
func hasNativeStoredReceiptMarker(raw []byte) (bool, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return false, fmt.Errorf("stored result must be object")
	}
	present := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return false, err
		}
		key := token.(string)
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return false, err
		}
		if strings.EqualFold(key, "result_format") || strings.EqualFold(key, "result_bytes") {
			present = true
			if key != "result_format" && key != "result_bytes" {
				return false, fmt.Errorf("unsupported native result marker spelling")
			}
		}
	}
	if _, err := d.Token(); err != nil {
		return false, err
	}
	if _, err := d.Token(); err != io.EOF {
		return false, fmt.Errorf("trailing stored result")
	}
	return present, nil
}

func nativeReceiptFields(raw []byte, allowed map[string]bool, required []string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("native receipt requires closed object")
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		if !allowed[key] || fields[key] != nil {
			return nil, fmt.Errorf("unknown/duplicate native receipt field")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("null native receipt field")
		}
		fields[key] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing native receipt bytes")
	}
	for _, key := range required {
		if fields[key] == nil {
			return nil, fmt.Errorf("missing native receipt field %s", key)
		}
	}
	return fields, nil
}
func decodeNativePublicResult(public []byte) (Result, error) {
	if len(public) > MaxNativeReceiptBytes {
		return Result{}, fmt.Errorf("native result exceeds supported receipt bound")
	}
	if _, err := nativeReceiptFields(public, map[string]bool{"result_format": true, "revision": true, "receipt_id": true, "event_cursor": true, "viewer_projection": true, "combat": true, "terminal": true}, []string{"result_format", "revision", "receipt_id", "event_cursor", "viewer_projection"}); err != nil {
		return Result{}, err
	}
	var result Result
	if err := json.Unmarshal(public, &result); err != nil {
		return Result{}, err
	}
	projection := bytes.TrimSpace(result.ViewerProjection)
	if !exactGameplayResultFormat(result.ResultFormat) || result.Revision < 0 || result.EventCursor < 0 || result.ReceiptID == "" || len(projection) == 0 || projection[0] != '{' {
		return Result{}, fmt.Errorf("invalid enclosed native public result")
	}
	result.Receipt = append([]byte(nil), public...)
	return result, nil
}
func decodeNativeStoredResult(raw []byte) (Result, error) {
	if len(raw) > maxNativeStoredReceiptBytes {
		return Result{}, fmt.Errorf("native stored receipt exceeds bound")
	}
	fields, err := nativeReceiptFields(raw, map[string]bool{"result_format": true, "result_bytes": true}, []string{"result_format", "result_bytes"})
	if err != nil {
		return Result{}, err
	}
	var envelope nativeStoredReceipt
	if err := json.Unmarshal(fields["result_format"], &envelope.ResultFormat); err != nil {
		return Result{}, err
	}
	if !exactGameplayResultFormat(envelope.ResultFormat) {
		return Result{}, fmt.Errorf("unsupported stored native result format")
	}
	if err := json.Unmarshal(fields["result_bytes"], &envelope.ResultBytes); err != nil {
		return Result{}, err
	}
	if len(envelope.ResultBytes) > (MaxNativeReceiptBytes+2)/3*4 {
		return Result{}, fmt.Errorf("native result encoded bytes exceed bound")
	}
	public, err := base64.StdEncoding.Strict().DecodeString(envelope.ResultBytes)
	if err != nil {
		return Result{}, err
	}
	if base64.StdEncoding.EncodeToString(public) != envelope.ResultBytes {
		return Result{}, fmt.Errorf("noncanonical native result base64")
	}
	result, err := decodeNativePublicResult(public)
	if err == nil && result.ResultFormat != envelope.ResultFormat {
		return Result{}, fmt.Errorf("stored result format disagrees with enclosed result")
	}
	return result, err
}
