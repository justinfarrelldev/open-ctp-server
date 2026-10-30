# Authenticated early scalar evidence at the ordinary command gateway

## Scope / integration contract

Worktree `/tmp/ctp-retail-ai-evidence-gateway`, branch `retail-ai-evidence-gateway`, base `ea13c10`. Original early commits `c8d1aff` and `81a47ef` were cherry-picked as **dependencies only** (`fe48284`, `04b7f62` locally). Integrate only this lane's own fix commit, not those dependency copies. Parent owns its early-core variants, P2 unknown handling, yield boundaries, root guards and phase-age policy. No early core, primary checklist, flaw IDs, client, reference assets or executable was edited. Read-only ignored `ctp2` symlink is used for existing tests.

This fixes the P1 review finding: raw checkpoint hashes/event-shaped objects are not execution evidence. The **final ordinary command gateway** now authenticates newly consumed scalar-body/rejection results against actual accepted-event records, while binding every new pending command to its attached actual ordinary command. Structural/source semantic validators remain required, but are not described as historical authentication.

The live heuristic is unchanged. This does not activate a retail controller or complete the ten-subsystem plan, native constructor interleaving, hybrid phase-age reconciliation, fullgame or whole-turn huge-map acceptance. Independent original-binary/vendor verification remains deferred/unverified. No new original-source flaw candidate is proposed; the reviewed forgery was a Go authority/integration defect.

## Exact seams

### Explicit fresh canonical profile

- `engine.AIControlState.EvidenceVerificationVersion`, JSON `evidence_verification_version,omitempty`.
- Version `engine.AIEvidenceVerificationVersion = "ctp2-ai-early-evidence-verification-v1"`.
- `engine.InitializeAIEvidenceVerification(State) (State,error)` requires the already explicit ordinary-body journal baseline, revision/event0, turn1, no cities, no saved work and no transient trace. It owns the returned state and rejects repeat/late/missing-history initialization. No old save is migrated. Null/duplicate/unsupported optional versions reject; absent fields and old opaque-work bytes retain their behavior.
- Parent must explicitly select this profile at supported fresh initialization **before eventual activation**. The new version is intentionally not enabled by default.

### Engine gateway

- `engine.Sources.VerifyAIEvidence func(engine.AIEvidenceRequest) error` is a **trusted canonical-side read-only** callback, not a controller-provided authority. `prepareApply` calls it after ordinary work sequence/hash CAS validation and before mechanics, ID, clock or RNG source use.
- Direct engine callers with strict work fail closed when the verifier is unavailable, including zero-claim initial/pure transitions. Ordinary commands without private work do not acquire new mechanics restrictions. Strict work cannot use a bookkeeping noop.
- Requests bind canonical game/actor/rules/catalog, exact old revision/event frontier/current turn, and only newly consumed claims. The engine derives them from OLD canonical work plus proposed work; a caller-supplied `EarlyCadenceOutcome` is never itself authentication.
- The bounded extractor verifies component bytes/digest/duplicate fields, closes the current early checkpoint's top-level schema and completion chronology, preserves consumed prefixes/constructor, rejects invented or discarded pending outcomes and unfinished turn rebinding, and binds body/rejection claims to the exact old pending request and actual allowed clocks.
- Every new pending request must match the attached command's ID, actor, type and actual normalized typed scalar body at the current revision/event/turn. An unrelated pass/noop cannot issue pending work. Already justified pure source handoffs with **no new pending** may accompany the next real ordinary action.
- Public `engine.NormalizeAIEvidencePayload` admits CLOSED supported proof bodies only. The private command-body normalizer follows existing shared typed scalar decoding and excludes ignored caller fields/private data; missing named values do not become zero. It does not grant command permission or add metadata to source decisions.

**Forthcoming parent phase-age archives:** the current extractor explicitly rejects unhandled same-version checkpoint fields and unfinished turn rotation. Parent reported a forthcoming archival outcome field. That requires a coordinated explicit extractor/authentication update before strict activation; it must not silently bypass verification or relabel actual historical turns. This lane did not invent that policy.

### Same locked service transaction / indexed SQL

- `service.evidenceSources(ctx, tx, oldState, sources)` installs the canonical verifier immediately at the existing `engine.Apply` call, inside the original locked game/aggregate command transaction. It overrides any configured generic callback for strict state. No second connection, independent mutable AI store or AI-side canonical lookup exists.
- `store.LoadAIEvidenceParent(ctx,*sqlx.Tx,gameID,actor,sequence,commandID)` performs indexed exact-game/exact-parent reads. Actor filtering occurs **before** row numbering, then the command token filters the actor-relative rows. Each closed body/rejection family returns at most2 matching records to detect duplicates without unbounded publication. Oversized facts become null and fail admission, never successful truncation.
- At most32 claimed parents and8MiB total returned evidence per ordinary command; every source/query loop checks context cancellation. There is no event-frontier scan, per-choice map index, hidden geography or foreign census.
- Service checks actual SQL parent sequence/revision, accepted event schema/sequence, observation family/game/rules/catalog pins, owner-relative ordinal, command ID/type, actual body execution turn and exact normalized request/body payload. It requires exactly one matching actual body OR actual rejection, not both. Missing/pruned/old/ambiguous records fail closed. Current government/research values, queued acceptance, receipt insertion or absent notifications are not evidence.
- Command/memory/result/event/receipt/outbox persistence remains the original single transaction/CAS. Immutable receipt replay uses its existing early return, not another execution/verification or RNG draw.

### Actual rejected payload (approved minimal shared extension)

`engine.AIRejectionObservation.CommandPayload`, JSON `command_payload,omitempty`, is populated ONLY for actual supported early scalar failed bodies under this strict profile. It is normalized from the typed command, never copied from ignored fields/work/credentials, never emitted for planning acceptance/immediate failed calls/discarded trials, and never invented for old history. Nil legacy rejection bytes remain unchanged. Trace/batch copying owns these payload bytes. The shared reader admits and canonicalizes this optional payload through JSONB; strict authentication requires its actual presence and exact match. This was explicitly approved by parent because the old rejection token/type alone could not authenticate a rejected request's payload.

## Source and executable acceptance

Source authority: read-only `ai/ctpai.cpp:CtpAi::BeginTurn:1380–1545` (government/PW/science/research before analysis/diplomacy and new readiness), `Diplomat::{InitStrategicState,NextStrategicState,ComputeCurrentStrategy}`, actual shared scalar body functions and actual failed planning-body notification/journal production. No original source bug is invented from the Go provenance defect.

Tests are Go-only. Fixed source fixture seed123, explicit ordinary history/strict profile at turn1, then a source scenario boundary at76; this is NOT a claim to simulate native fresh-game personality/RNG interleaving or the preceding75 turns.

- Final ordinary engine rejects forged success/rejection after REAL queued government acceptance, with no actual body history and no mechanics/memory/RNG mutation.
- Initial pending cannot attach to pass/noop, wrong token/actor/type/body; absent verifier fails closed. Canceled verifier uses no IDs and publishes no state/events. Unknown additional outcome channels reject rather than silently escaping authentication.
- Real PostgreSQL16 **full `Service.ExecuteAICommand`** uses connection-local TEMP game/player/aggregate/snapshot/event/receipt/outbox tables. Actual government -> later ordinary government overwrite -> recovered ORIGINAL body -> PW58 -> science100/stored50 -> Z -> new readiness -> real pass. Each command reloads canonical state; every consumed result is authenticated inside the same locked transaction. Foreign canary insertion preserves own evidence; receipt replay and original CAS remain intact; no verification RNG draws.
- Real queued research becomes illegal after an earlier ordinary technology theft grants Z. Normal resolution produces actual rejected research and its normalized request payload. Actual event JSONB -> owner history -> positive rejection -> ordinary next-command/work transaction succeeds. Payload substitution, missing old payload, wrong parent pin, duplicate and oversized actual records reject before IDs/RNG/receipts. Foreign rejection rows do not change own ordinal/proof.
- The rejection fixture uses existing internal `unit_id` ordering metadata on the research command so the theft actually executes first; the scalar body remains exactly `advance_id:Z`. Ignored/private caller canary fields do not enter evidence. This is a shared command-resolution fixture, not an invented native AI ordering rule or client/API entitlement.
- Profile admission/legacy omission and payload deep-copy tests; existing human/legacy/controller authority/history suites remain green. The profile's new rejected payload is absent outside strict AI owner journaling.

## RED → GREEN → refactor evidence

- Missing-API RED: `/tmp/ctp-evidence-gateway-red.log` (`InitializeAIEvidenceVerification`, verifier seam, optional rejected payload absent).
- Missing service hook API RED: `/tmp/ctp-evidence-service-red.log`.
- Runtime malformed optional rejected-body payload admission RED: `/tmp/ctp-evidence-profile-red.log`.
- Runtime rejected-payload trace alias RED: `/tmp/ctp-evidence-clone-red.log`.
- Runtime strict command normalizer incorrectly rejected existing ignored ordinary metadata: `/tmp/ctp-evidence-normalized-command-red.log`; corrected typed-value extraction, without publishing ignored fields.
- Runtime same-version unknown outcome channel accepted RED: `/tmp/ctp-evidence-schema-red.log`; fixed closed extraction rather than trusting hidden claimed-history fields.
- Runtime missing pending revision falsely treated as known0 RED: `/tmp/ctp-evidence-missing-clock-red.log`; fixed exact source-wire canonical admission for pending/completion/outcome shapes, retaining required zero fields and one spelling. This is encoding integrity, never substituted for actual-record authentication. GREEN: `/tmp/ctp-evidence-canonical-green.log`.
- Actual JSONB rejection payload whitespace initially exposed missing optional payload normalization; canonicalization was added to the existing reader. Fixture-only corrections are NOT source/production RED claims: original-versus-JSONB raw rules/receipt ordering comparisons, absent adjacent test cell, missing `{}` command payload, and initial missing helper imports.
- GREEN before/refactor/after: `/tmp/ctp-evidence-pre-refactor-green.log`, `/tmp/ctp-evidence-refactor-green.log`, `/tmp/ctp-evidence-review-green.log`. Refactor centralizes the single spelling of scalar payload fields and keeps authority outside AI.
- Actual PostgreSQL GREEN: `/tmp/ctp-evidence-postgres-review.log` (earlier boundary run), `/tmp/ctp-evidence-postgres-green.log`, plus final full/race suites below.

## Final validation / ownership

With `CTP_ORIGINAL_AI_INSTALLATION=/home/justi/Projects/ctp-client/ctp2` and the supplied disposable PostgreSQL16 DSN on32794:

- `go test ./... -count=1` PASS — `/tmp/ctp-evidence-all-green.log`. Parent-approved validation-only exact freeze327 was generated, exercised, then BOTH shared freeze files were restored to dependency HEAD. No freeze change is delivered. Existing fullgame tests are regression gates, NOT complete new native-game acceptance.
- `go test -race ./internal/gameplay/ai ./internal/gameplay/engine ./internal/gameplay/service ./internal/gameplay/store -count=1` PASS — `/tmp/ctp-evidence-race-green.log` (selected installation/actual PG enabled).
- `go vet ./...` PASS — `/tmp/ctp-evidence-vet-green.log`.
- Normal unmodified `swag init` pre-commit hook must run for the own atomic commit. Commit/no-staged-files evidence is in the final handoff.

Parent integration review: combined with `8525a74` root guards/yield/normal-unknown handling and `ca5b21f` economic source changes, focused actual PostgreSQL evidence/early/rejection tests, fresh full selected-installation suite, AI/engine/service/store race suites and `go vet ./...` pass. Exact production freeze333 is regenerated; logs `/tmp/ctp-evidence-integrated-{focused,all,race,vet}.log`. Normal unchanged hook is retained. Review confirms source/data closure and other components are NOT authenticated by this early-only callback; those gates remain separate work.

Remaining: parent integration of strict profile selection, exact original/root semantic guards and source-program validation, forthcoming archived outcomes, phase-age policy, all other history families' authority, all ten controller subsystems and whole-game/huge-map activation acceptance. This version authenticates current early scalar completion proofs only; it is not universal authentication of supplied strategic facts, constructor personality, unrelated components or all historical families. Never reuse it as a claimed completion gate for those scopes.
