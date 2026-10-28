# Command-coupled private AI progress

This increment implements the **persistence/authority boundary**, not the full retail controller. Production game creation does not yet populate the new pin; the heuristic driver remains active. Governor/goal/diplomatic producers, their complete typed memory model, full action sequencing and policy activation remain unfinished. Independent retail execution/authenticity verification is deferred by user instruction.

## Contract

`engine.State.AIControl` is optional. Absent pins preserve legacy save bytes and existing receipt hashes; no automatic policy upgrade occurs. The explicit `ctp2-2003-ai-controller-v1` persistence protocol binds game, rules hash and selected AI catalog hash. These hashes identify data, not provenance. A future supported-game activation must also supply and validate the actual selected catalog/policy; this metadata alone does not do that.

Each active AI actor has at most one work record with turn, monotonically increasing sequence, byte digest and owned checkpoint bytes. The envelope is bounded to 8 MiB, requires canonical UTF-8 JSON with the supported `schema`, and preserves exact numeric lexemes without float64 conversion. Arbitrary controller fields remain opaque: the boundary does **not** validate future scheduler/governor graphs or establish that a future fact producer uses only authorized intelligence. Such producers must supply their own strict typed codecs/source-backed tests.

Checkpoint bytes use JSON base64 rather than an embedded JSON object. PostgreSQL `jsonb` may reorder/reformat nested objects and numbers; that must not corrupt checkpoint digests on reload. A genuine runtime regression demonstrated this before the representation was corrected.

## Ordinary command transaction

An internal `AIWorkTransition` carries the prior sequence/digest and next actor-bound work. Engine admission rejects legacy/unsupported pins, human/foreign actors, wrong turns, malformed bytes/digests, stale prior work and uint64 wrap **before** mechanics or event-ID/RNG-source consumption. Accepted ordinary mechanics attach progress to the same next canonical state/revision. Failed mechanics leave input/progress untouched. Terminal completion discards pending work while retaining the explicit pin.

`AIGateway.Submit` passes this private envelope through `Service.ExecuteAICommand`, the existing row lock, expected-revision checks, receipt, aggregate update, event and outbox transaction. The request digest binds private work as well as the visible action. Identical retries return the original stored receipt without advancing work again; changing only the checkpoint under an existing key conflicts. Human submissions and cross-game pins are rejected. The private envelope is not an HTTP/JSON command-request field and is not inserted into public action payloads, events or receipts' viewer projections.

For simultaneous/hybrid planning, work advances at **intent acceptance**. It is stripped from persisted queued ordinary orders and is not applied again during resolution. This preserves the server's existing turn-policy-v1 semantics; it is not proof of complete retail task cadence or successful eventual execution. Future controllers must distinguish accepted intents from resolved mechanics.

## Read/restart/privacy boundary

`AIGateway.ControllerInput` obtains one aggregate revision and returns exactly its existing viewer projection, static pin identifiers and **only that AI actor's** independently owned progress. Canonical state and other controllers' memory remain inside the adapter. Cancellation before the read is honored; this increment does not add cancellation-aware SQL methods to the existing store.

Private work participates in normal canonical gameplay hashes/save/replay. Canonical ordering is actor-ID based and does not mutate callers. Reflection-based execution cloning and decoded-state cache hits own the added pointer/slice/byte fields. Tests cover restart before queued resolution, exact artifact/RNG equality, legacy omission/hash stability, admission, ordinary-mechanics failure, service commit/event-write rollback, receipt substitution and public snapshot/SSE noninterference.

## Evidence and review

Architecture references are `engine.Apply/finalizeApply/policyEnvelope`, `Service.executeControllerCommand` and `store.PersistCommandInTx`. This is server persistence integration, not a new CTP2 gameplay algorithm; retail scheduling references remain `ai/ctpai.cpp` and `ai/strategy/scheduler/scheduler.cpp`. The scheduler component described in [execution](retail-ai-execution.md) is not yet connected to a complete controller producer.

- Missing-API RED: `/tmp/ctp-retail-ai-durable-work-red.log`, `/tmp/ctp-retail-ai-durable-service-red.log`, `/tmp/ctp-retail-ai-durable-input-red.log`.
- Genuine JSON-storage-format runtime RED: `/tmp/ctp-retail-ai-durable-jsonb-red.log`.
- Boundary GREEN: `/tmp/ctp-retail-ai-durable-boundary-green.log`.
- Subsequent queue/terminal/hash/cache/SSE review invariants were already green; they are not claimed as failures.
- Full tests/race/vet: `/tmp/ctp-retail-ai-durable-{all-tests,race,vet}.log`. Exact production freeze inventory: 148 files. Normal hook remains unchanged.

The SQL transaction tests use sqlmock with inspection of the actual aggregate argument and injected persistence failure; they are not a new independent PostgreSQL or retail-binary integration oracle.
