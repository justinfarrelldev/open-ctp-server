package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Frozen complete read contracts before preparation. Domain validation remains
// outside these raw decoders and is never a cached outcome.
func originalControllerWorkRootRead(ctx context.Context, input ControllerInput) (map[string]json.RawMessage, error) {
	if ctx == nil {
		return nil, fmt.Errorf("controller checkpoint requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateControllerIdentity(input.Identity()); err != nil {
		return nil, err
	}
	if input.Version != engine.AIControllerVersion {
		return nil, fmt.Errorf("unsupported controller checkpoint version")
	}
	schema, _ := json.Marshal(engine.AIControllerVersion)
	if input.Work == nil {
		return map[string]json.RawMessage{"schema": schema}, nil
	}
	work := input.Work
	if work.PlayerID != input.Projection.ViewerPlayerID || work.Turn > input.Projection.Turn {
		return nil, fmt.Errorf("foreign/future controller checkpoint work")
	}
	checked, err := engine.NewAIPlayerWork(work.PlayerID, work.Turn, work.Sequence, work.Data)
	if err != nil || checked.ContentHash != work.ContentHash {
		return nil, fmt.Errorf("invalid controller work bytes/digest")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(work.Data, &root); err != nil {
		return nil, err
	}
	return root, nil
}
func originalControllerEnvelopeRead(ctx context.Context, raw []byte, maxBytes int, target any) error {
	if ctx == nil {
		return fmt.Errorf("controller component requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if maxBytes < 1 || maxBytes > engine.MaxAIWorkBytes || len(raw) == 0 || len(raw) > 2*maxBytes+512 {
		return fmt.Errorf("controller component envelope exceeds bound")
	}
	var envelope controllerComponentEnvelope
	if err := decodeStrictControllerJSON(raw, &envelope); err != nil {
		return err
	}
	if len(envelope.Data) == 0 || len(envelope.Data) > maxBytes || !controllerHashValid(envelope.SHA256) {
		return fmt.Errorf("invalid controller component bytes/digest")
	}
	sum := sha256.Sum256(envelope.Data)
	if hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return fmt.Errorf("controller component digest mismatch")
	}
	if err := decodeStrictControllerJSON(envelope.Data, target); err != nil {
		return err
	}
	canonical, err := json.Marshal(target)
	if err != nil || !bytes.Equal(canonical, envelope.Data) {
		return fmt.Errorf("noncanonical controller component")
	}
	return ctx.Err()
}

func controllerPreparedReadFixture(t *testing.T) ([]byte, []byte) {
	t.Helper()
	data := []byte(`{"count":9007199254740993}`)
	sum := sha256.Sum256(data)
	raw, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	root := []byte(`{"extension":{"count":9007199254740993},"schema":"` + engine.AIControllerVersion + `"}`)
	return root, raw
}
func ownedRootReadReference(root map[string]json.RawMessage) map[string]json.RawMessage {
	copy := make(map[string]json.RawMessage, len(root))
	for key, value := range root {
		copy[key] = append(json.RawMessage(nil), value...)
	}
	return copy
}

type controllerReadBenchmarkTarget struct {
	Rows []int64 `json:"rows"`
}

func BenchmarkControllerPrivateReadPreparation(b *testing.B) {
	target := controllerReadBenchmarkTarget{Rows: make([]int64, 128)}
	for n := range target.Rows {
		target.Rows[n] = 9007199254740993 + int64(n)
	}
	data, err := json.Marshal(target)
	if err != nil {
		b.Fatal(err)
	}
	sum := sha256.Sum256(data)
	raw, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		b.Fatal(err)
	}
	rootData, err := json.Marshal(map[string]json.RawMessage{"schema": json.RawMessage(`"` + engine.AIControllerVersion + `"`), "component": raw, "unknown": json.RawMessage(`9007199254740993`)})
	if err != nil {
		b.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork("own", 1, 1, rootData)
	if err != nil {
		b.Fatal(err)
	}
	in := ControllerInput{Version: engine.AIControllerVersion, GameID: 7, RulesHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), Projection: visibility.Projection{ViewerPlayerID: "own", Turn: 1}, Work: &work}
	ctx := context.Background()
	if _, err := controllerWorkRoot(ctx, in); err != nil {
		b.Fatal(err)
	}
	if err := decodeCanonicalControllerEnvelope(ctx, raw, 65536, &target); err != nil {
		b.Fatal(err)
	}
	b.Run("RootOriginal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if _, err := originalControllerWorkRootRead(ctx, in); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("RootPrepared", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if _, err := controllerWorkRoot(ctx, in); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("EnvelopeOriginal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			var out controllerReadBenchmarkTarget
			if err := originalControllerEnvelopeRead(ctx, raw, 65536, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("EnvelopePrepared", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			var out controllerReadBenchmarkTarget
			if err := decodeCanonicalControllerEnvelope(ctx, raw, 65536, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
}

var controllerReadRootSink map[string]json.RawMessage

func TestControllerReadPreparationDoesNotRepeatRootJSONParsing(t *testing.T) {
	raw, _ := controllerPreparedReadFixture(t)
	root, err := preparedControllerRoot(raw)
	if err != nil {
		t.Fatal(err)
	}
	baseline := testing.AllocsPerRun(128, func() { controllerReadRootSink = ownedRootReadReference(root) })
	actual := testing.AllocsPerRun(128, func() {
		var err error
		controllerReadRootSink, err = preparedControllerRoot(raw)
		if err != nil {
			t.Fatal(err)
		}
	})
	if actual > baseline+1 {
		t.Fatal("repeat private-root JSON parsing", actual, baseline)
	}
}
func TestControllerReadPreparationDoesNotRepeatVerifiedBase64Envelope(t *testing.T) {
	_, raw := controllerPreparedReadFixture(t)
	if _, err := preparedControllerEnvelopeData(raw, 1024); err != nil {
		t.Fatal(err)
	}
	allocations := testing.AllocsPerRun(128, func() {
		if _, err := preparedControllerEnvelopeData(raw, 1024); err != nil {
			t.Fatal(err)
		}
	})
	if allocations > 1 {
		t.Fatal("repeat private-envelope JSON/base64/digest work", allocations)
	}
}

func controllerRootReadInput(t *testing.T) ControllerInput {
	t.Helper()
	raw, _ := controllerPreparedReadFixture(t)
	work, err := engine.NewAIPlayerWork("own", 1, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	return ControllerInput{Version: engine.AIControllerVersion, GameID: 7, RulesHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), Projection: visibility.Projection{ViewerPlayerID: "own", Turn: 1}, Work: &work}
}

func TestControllerReadRootFullOriginalContractAndCurrentMetadata(t *testing.T) {
	in := controllerRootReadInput(t)
	contexts := []context.Context{context.Background(), nil}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	contexts = append(contexts, cancelled)
	changes := []func(*ControllerInput){func(*ControllerInput) {}, func(i *ControllerInput) { i.Work = nil }, func(i *ControllerInput) { i.Version = "bad" }, func(i *ControllerInput) { i.RulesHash = "bad" }, func(i *ControllerInput) { i.Work.PlayerID = "foreign" }, func(i *ControllerInput) { i.Work.Turn = 2 }, func(i *ControllerInput) { i.Work.Sequence = 0 }, func(i *ControllerInput) { i.Work.ContentHash = strings.Repeat("0", 64) }, func(i *ControllerInput) { i.Work.Data = append([]byte(nil), i.Work.Data...); i.Work.Data[0] = '!' }}
	for _, ctx := range contexts {
		for n, change := range changes {
			input := in
			work := *in.Work
			input.Work = &work
			change(&input)
			before := append([]byte(nil), input.WorkDataForReadTest()...)
			want, oldErr := originalControllerWorkRootRead(ctx, input)
			got, newErr := controllerWorkRoot(ctx, input)
			if (oldErr == nil) != (newErr == nil) || oldErr != nil && oldErr.Error() != newErr.Error() || oldErr == nil && !reflect.DeepEqual(got, want) {
				t.Fatal("complete root contract changed", n, oldErr, newErr)
			}
			if !bytes.Equal(before, input.WorkDataForReadTest()) {
				t.Fatal("root read changed private work")
			}
		}
	}
	first, err := controllerWorkRoot(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	first["schema"][0] = '!'
	first["extension"] = []byte(`false`)
	delete(first, "schema")
	again, err := controllerWorkRoot(context.Background(), in)
	want, oldErr := originalControllerWorkRootRead(context.Background(), in)
	if err != nil || oldErr != nil || !reflect.DeepEqual(again, want) {
		t.Fatal("returned root borrowed cached/input map", err, oldErr)
	}
}
func (i ControllerInput) WorkDataForReadTest() []byte {
	if i.Work == nil {
		return nil
	}
	return i.Work.Data
}

type controllerReadCount struct {
	Count int64 `json:"count"`
}
type hostileControllerReadTarget struct{}

func (*hostileControllerReadTarget) UnmarshalJSON(raw []byte) error {
	raw[0] = '!'
	return fmt.Errorf("hostile target")
}

type cancellingControllerReadTarget struct {
	Count  int64 `json:"count"`
	cancel context.CancelFunc
}

func (t *cancellingControllerReadTarget) UnmarshalJSON(raw []byte) error {
	var value controllerReadCount
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	t.Count = value.Count
	t.cancel()
	return nil
}

func TestControllerReadEnvelopeFullBoundsErrorsTargetAndCancellationContract(t *testing.T) {
	_, valid := controllerPreparedReadFixture(t)
	corpus := [][]byte{valid, nil, []byte(`null`), []byte(`{}`), []byte(`{} {}`), []byte(`{"data":"YQ==","sha256":"bad"}`), []byte(`{"data":"!","sha256":"` + strings.Repeat("a", 64) + `"}`), []byte(`{"data":"YQ==","sha256":"` + strings.Repeat("a", 64) + `"}`)}
	for _, body := range []string{` {"count":9007199254740993}`, `{"unknown":1}`, `{"count":"bad"}`, `{"count":9007199254740993}`} {
		sum := sha256.Sum256([]byte(body))
		raw, _ := json.Marshal(controllerComponentEnvelope{Data: []byte(body), SHA256: hex.EncodeToString(sum[:])})
		corpus = append(corpus, raw)
	}
	for _, raw := range corpus {
		for _, bound := range []int{0, 2, 1024, engine.MaxAIWorkBytes + 1} {
			var want, got controllerReadCount
			oldErr := originalControllerEnvelopeRead(context.Background(), raw, bound, &want)
			newErr := decodeCanonicalControllerEnvelope(context.Background(), raw, bound, &got)
			if (oldErr == nil) != (newErr == nil) || oldErr != nil && oldErr.Error() != newErr.Error() || oldErr == nil && want != got {
				t.Fatal("full envelope/target/bound contract changed", bound, oldErr, newErr)
			}
		}
	}
	var count controllerReadCount
	if err := decodeCanonicalControllerEnvelope(context.Background(), valid, 1024, &count); err != nil {
		t.Fatal(err)
	}
	if err := decodeCanonicalControllerEnvelope(context.Background(), valid, 1024, &struct{}{}); err == nil {
		t.Fatal("warm envelope bypassed current target unknown-field checks")
	}
	if err := decodeCanonicalControllerEnvelope(context.Background(), valid, 1024, &hostileControllerReadTarget{}); err == nil {
		t.Fatal("hostile target did not run")
	}
	if err := decodeCanonicalControllerEnvelope(context.Background(), valid, 1024, &count); err != nil {
		t.Fatal("target mutated cached envelope data", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	target := cancellingControllerReadTarget{cancel: cancel}
	if err := decodeCanonicalControllerEnvelope(ctx, valid, 1024, &target); !errors.Is(err, context.Canceled) {
		t.Fatal("warm read skipped final cancellation", err)
	}
	if err := decodeCanonicalControllerEnvelope(nil, valid, 1024, &count); err == nil {
		t.Fatal("warm read skipped nil context")
	}
}

func TestControllerReadPreparationSharedLimitsFIFOOwnershipAndConcurrency(t *testing.T) {
	raw, envelope := controllerPreparedReadFixture(t)
	memo := newControllerReadPreparation(2, 4096)
	if _, err := memo.root(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := memo.envelope(envelope, 1024); err != nil {
		t.Fatal(err)
	}
	if _, err := memo.root(raw); err != nil {
		t.Fatal(err)
	}
	third := []byte(`{"third":3}`)
	if _, err := memo.root(third); err != nil {
		t.Fatal(err)
	}
	if _, found := memo.get(controllerRootRead, raw); found {
		t.Fatal("hit refreshed FIFO age")
	}
	if len(memo.entries) != 2 || len(memo.order) != 2 || memo.bytes > 4096 {
		t.Fatal("shared root/envelope limits failed")
	}
	owned := newControllerReadPreparation(4, 4096)
	input := append([]byte(nil), raw...)
	if _, err := owned.root(input); err != nil {
		t.Fatal(err)
	}
	input[0] = '!'
	if _, err := owned.root(raw); err != nil {
		t.Fatal("memo borrowed input key", err)
	}
	data, err := owned.envelope(envelope, 1024)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = '!'
	again, err := owned.envelope(envelope, 1024)
	if err != nil || again[0] != '{' {
		t.Fatal("memo borrowed returned decoded data", err)
	}
	for _, small := range []*controllerReadPreparation{newControllerReadPreparation(0, 4096), newControllerReadPreparation(4, len(raw)-1), newControllerReadPreparation(4, 0)} {
		if _, err := small.root(raw); err != nil {
			t.Fatal(err)
		}
		if len(small.entries) != 0 {
			t.Fatal("disabled/oversized retained")
		}
	}
	bounded := newControllerReadPreparation(4, len(raw)+1)
	if _, err := bounded.root(raw); err != nil {
		t.Fatal(err)
	}
	if len(bounded.entries) != 0 {
		t.Fatal("decoded payload not counted in budget")
	}
	wide := map[string]int{}
	for n := 0; n <= maxPreparedControllerRootKeys; n++ {
		wide[fmt.Sprint(n)] = n
	}
	large, _ := json.Marshal(wide)
	wideMemo := newControllerReadPreparation(4, 1<<20)
	if _, err := wideMemo.root(large); err != nil {
		t.Fatal(err)
	}
	if _, found := wideMemo.get(controllerRootRead, large); found {
		t.Fatal("metadata entry limit ignored")
	}
	for _, bad := range [][]byte{[]byte(`{"broken":`), []byte(`[]`)} {
		if _, err := owned.root(bad); err == nil {
			t.Fatal("malformed root accepted")
		}
		if _, found := owned.get(controllerRootRead, bad); found {
			t.Fatal("root parse error retained")
		}
	}
	badEnvelope := []byte(`{"data":"YQ==","sha256":"` + strings.Repeat("a", 64) + `"}`)
	if _, err := owned.envelope(badEnvelope, 1024); err == nil {
		t.Fatal("invalid digest accepted")
	}
	if _, found := owned.get(controllerEnvelopeRead, badEnvelope); found {
		t.Fatal("digest error retained")
	}
	domains := newControllerReadPreparation(4, 4096)
	if _, err := domains.root(envelope); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.envelope(envelope, 1024); err != nil {
		t.Fatal(err)
	}
	if len(domains.entries) != 2 {
		t.Fatal("root and envelope key domains collided")
	}
	concurrent := newControllerReadPreparation(4, 4096)
	var wg sync.WaitGroup
	failed := make(chan error, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			variant := []byte(fmt.Sprintf(`{"schema":"%s","worker":%d}`, engine.AIControllerVersion, worker))
			body := []byte(fmt.Sprintf(`{"count":%d}`, worker))
			sum := sha256.Sum256(body)
			variantEnvelope, _ := json.Marshal(controllerComponentEnvelope{Data: body, SHA256: hex.EncodeToString(sum[:])})
			for k := 0; k < 40; k++ {
				root, err := concurrent.root(variant)
				if err != nil {
					failed <- err
					return
				}
				root["schema"][0] = '!'
				data, err := concurrent.envelope(variantEnvelope, 1024)
				if err != nil {
					failed <- err
					return
				}
				data[0] = '!'
			}
		}(n)
	}
	wg.Wait()
	close(failed)
	for err := range failed {
		t.Fatal(err)
	}
	if len(concurrent.entries) != 4 || concurrent.bytes > 4096 || len(concurrent.order) != len(concurrent.entries) {
		t.Fatal("concurrency escaped shared bounds")
	}
	total := 0
	for _, key := range concurrent.order {
		value, found := concurrent.entries[key]
		if !found {
			t.Fatal("eviction lost FIFO key")
		}
		total += value.bytes
	}
	if total != concurrent.bytes {
		t.Fatal("concurrent shared byte accounting changed")
	}
}
