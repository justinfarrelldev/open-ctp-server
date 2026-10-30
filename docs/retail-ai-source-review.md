# Independent source/code review — bounded integration batch

## Scope and isolation

Review worktree `/tmp/ctp-retail-ai-source-review`, branch `retail-ai-source-review`, base `da57ef8`. Reviewed parent changes `bdcec8f`, `32c52f5`, `da57ef8` (including missing-enemy-intelligence correction), and exact extracted AI files from worker commits `c8d1aff`, `81a47ef`. Extracted worker production/tests are **untracked review inputs**, not this review's implementation. No parent/unrelated worktree, original assets, client, executable, production policy, primary checklist, flaw IDs or shared freeze changes are delivered.

This is SOURCE/CODE review, not original-binary/vendor/external certification. The live heuristic stays unchanged. Full supported versioned replacement still requires all ten primary-plan subsystems, complete-game and whole-turn huge-map acceptance. Existing fullgame tests do not prove the new native controller complete. No Wine/reference execution was requested or attempted.

Read required README, AGENTS, known-server-issue, both client-discovered reports, complete primary plan/checklist/flaws, bounded evidence docs, actual implementation/tests, and relevant read-only original source under `/home/justi/Projects/open-ctp-server/ctp2/ctp2_source_code/ctp2_code`.

**Parent steering received during review:** main is now ea13c10 with diplomacy integration outside this bounded lane. Parent reports uncommitted root integration calling `strategicCheckpointFromRoot` on original/final work and `ValidateEarlyCadenceDraft` on changed keys, plus source-boundary `YieldBefore`/`Yielded` handoffs before Selection/Readiness and an interposed ordinary-body/CAS/restart test. Those changes were not extracted, independently reviewed, or duplicated here; integration commit/review remains pending. Finding1 specifically invokes BOTH component validators directly and still reproduces, so root wiring alone is not its mitigation. Explicit yields address the separate interposed-source-body boundary; they do not by themselves resolve stale invocation turns or incomplete-knowledge errors in the reviewed snapshots.

## Ranked findings

### 1. P1 — Raw strategic drafts can mint body-outcome evidence

**Files:** worker `strategic_checkpoint.go:314–339`, `early_cadence_outcome.go:105–126`; same paths under `internal/gameplay/ai/` in this review worktree. `ValidateEarlyCadencePolicy` proves static catalog consistency, not actual outcome provenance.

**Demonstration:** real simultaneous ordinary government command is accepted as `command.queued`; journal has zero body rows and current government is not `NEXT_G`. Read its saved pending checkpoint. In a checksum-correct raw draft, copy that pending request into `Completed[0]`, supply a new `EarlyCadenceOutcome` with matching token/body type/payload and current revision/sequence, clear Pending and set phase PW. Both documented integration validators accept it. No government body happened. The draft validator merely requires the old pending request to match and a nonnil structurally valid outcome, then skips reexecution for that completion.

**Independent runtime RED:** `internal/gameplay/ai/source_review_early_cadence_test.go::TestSourceReviewEarlyCadenceRawDraftCannotMintQueuedBodyProof`; `/tmp/ctp-source-review-forged-red.log` reports `raw private-work draft minted government body success ... without any actual body observation`.

**Impact:** source callback history can be advanced using an invented body/rejection result through the raw-memory seam. This undermines the claimed forged-memory/outcome integrity guarantee, even after parent adds the documented root validators. **Not an HTTP/client exploit:** AI work remains internal; trusted caller execution can avoid this path. It is nevertheless a concrete validator hole if arbitrary internal drafts must be rejected, as the work contract requires.

**Fix direction:** validate newly consumed outcome evidence against an authoritative admitted owner-history/result source at the transition seam, or carry non-caller-mintable producer provenance into draft validation. A matching token, digest, event name and payload alone are not evidence that the body executed. Preserve actual result turn/frontier, rejected/stale rollback, and no bookkeeping writes. Add raw body and raw rejection forgery regressions; do not treat another syntactic wrapper/hash as provenance.

**Confidence:** high reproduction/source-code confidence; security exposure is limited to the internal work boundary, not an established external vulnerability. Go validation/integration defect, NOT an original CTP2 bug.

### 2. P1 activation blocker, already documented open — Successful queued-body recovery has no path out of an old invocation

**Files:** worker `early_cadence.go:249–276`, `strategic_checkpoint.go:303–306`.

**Demonstration:** in BOTH actual simultaneous and hybrid planning, issue government at invocation turn1; close both players normally; government executes and actual history is recoverable at current turn2. Feeding that exact positive outcome advances the draft to PW, clears Pending, but returns no next command. Three subsequent plans on that resulting draft return no command, no work, no DONE. Future turns also cannot match invocation turn1. Only DONE may rotate a turn; the draft validator disallows rebasing an unfinished invocation. All facts can be available and history fully drained: recovery alone cannot make progress.

**Independent passing witness:** `TestSourceReviewEarlyCadenceRecoveredQueuedBodyRemainsPermanentlyBlocked`, both mode subtests. `/tmp/ctp-source-review-early-red.log` records `actual recovered government turn=1, current=2; 3 retries stuck at public-works without any command/work`. The witness does NOT endorse this as desired behavior and does not write a bookkeeping pass. Existing worker tests/documentation also acknowledge this missing phase-age/abort policy.

**Source:** `ai/ctpai.cpp:1380–1545` runs government → PW → science → research → map analysis/diplomacy → periodic work → new readiness in one BeginTurn invocation. Copying today's facts into yesterday's callback would be incorrect, but permanent blockage is not supported live replacement either. Other externally advanced/timed-out unfinished invocations have the same issue.

**Fix direction:** parent-owned, explicitly versioned phase-age reconciliation/abort or queue-resolution orchestration preserving actual historical callbacks and ordinary authority; test actual hybrid and simultaneous complete multi-action cadence after restart. Do NOT merely remove the turn guard or infer effects from current fields. This is an incomplete supported-mode integration contract, not a claim that the bounded history adapter lies about recovered results.

**Confidence:** high. Known open requirement; blocks activation, not independent rejection of a deliberately partial component.

### 3. P2 — Expected incomplete strategic knowledge becomes an error instead of blocked work

**Files:** worker `early_cadence.go:280–299`; existing `retained_strategic_policy.go:86–88` intentionally rejects incomplete advancement.

**Demonstration:** fixed seed123/turn76, execute actual government, PW58, science100, Z research bodies. Recover the research outcome. With no Facts supplied, `PlanEarlyCadence` correctly returns normal unknown/blocked work. With valid bound Facts containing `MaximumThreat=nil` and `Incomplete=true`, it instead returns `retained next strategy needs complete observer predicates`, discarding the returned pure outcome progress. This is normal input from the actual observed producer for a contacted opponent, not malformed data.

**Independent runtime RED:** `TestSourceReviewEarlyCadenceIncompleteSelectionIsBlockedNotError`; `/tmp/ctp-source-review-early-red.log`.

**Fix direction:** preflight source selection completeness in the planner and stop normally before attempting the retained transition; preserve any already justified pure progress for later real-command coupling. Continue rejecting malformed/foreign/future facts. Do not restore absent-enemy-as-zero. Add both absent and incomplete-facts equivalence/retry cases. No production fix was authorized/made in this review.

**Confidence:** high reproduction; operational severity depends on parent's error/backoff handling. Go integration bug, NOT original source defect.

## Parent follow-up status (implementation not yet full activation)

Parent reproduced/fixed the independent P2 with `TestEarlyCadenceIncompleteSelectionBlocksNormallyAndRetainsBodyProgress`: typed `ErrOriginalStrategicObservationIncomplete` leaves the planner normally blocked while preserving actual research-body progress; malformed inputs still error. Runtime RED/GREEN logs `/tmp/ctp-early-integrated-unknown-{red,green}.log`.

Parent additionally reproduced/fixed generic batch source phase skipping and malformed original-component admission, and added explicit source-boundary yields before Selection/Readiness. These are not substitutes for authenticating consumed historical outcomes. P1 provenance is now addressed for the explicitly fresh strict early profile by the dedicated canonical event-backed ordinary gateway: newly consumed scalar/rejection claims are checked against actual event parents inside the original locked transaction before mechanics/IDs/RNG, and new pending requests bind the attached actual command. See [gateway evidence](retail-ai-evidence-gateway.md). Old opaque-memory/legacy semantics are intentionally not migrated; component hashes/structural validators alone still are not authentication. Other component families and constructor closures still require their own coordinated authority integration. The early scalar hybrid/simultaneous stale-invocation dead-end is now addressed by explicitly versioned shared management timing and V2 EXPIRED/archive/actual-history/locked-queue reconciliation; [integration evidence](retail-ai-early-reconciliation.md) includes actual four-mode PostgreSQL, every phase, same-turn hybrid drain and eight-round bounded retention. This does not imply whole-controller profile selection, all-family authority or complete-game acceptance. No result has been inferred from a current scalar or old facts relabelled as current. Broad primary requirements remain unchecked.

## Source-backed checks without additional findings

- **Cadence/retention:** traced `CtpAi::BeginTurn`, `Diplomat::{InitStrategicState,NextStrategicState,ComputeCurrentStrategy}`, Init/Next callback selection and generated composition. Early government/PW/science/research uses previous policy; readiness uses new policy; Next merges into retained current, not fresh discovery defaults. Native ordinal0 bypasses unused dynamic facts. Command IDs bind constructor birth/turn/phase, not work counters/caller tokens. Existing restart/old-retarget/last-counter tests pass.
- **Difficulty:** `Player.cpp:421,461–466,502+`, `gameinit.cpp:400–439`, `Advances.cpp:800–822`, `bldque.cpp:973,1011`, DiffDB adjustment functions. Intentional source handicaps are correctly classified as exclusions, not original defects. Explicit opt-in policy bypasses hidden-rank price reads and float multiplier1 loss, shares initial chance/cap choice, preserves source row/draw chronology and old nil-policy branches. Startup/new neutral tests and integer/overflow admission tests pass. Full constructor interleaving/RNG activation is still open, not certified by these tests.
- **Actual scalar journal:** shared `applyValidatedMutation` success hook, trace trial/round cloning, fresh explicit profile, final accepted event, service same-snapshot authorization, SQL family substitution. Actual successful typed requests only; no command.queued/current-value inference; owner filtering precedes ordinal numbering, partial parents and fixed frontier remain explicit. Actual PostgreSQL16 TEMP-table command→JSONB→SQL→typed-admission, rollback and foreign-byte noninterference pass.
- **Threat/intelligence:** `MapAnalysis::BeginTurn` and `GetMaxThreat:482–493`, `ArmyData::GetArmyStrength:7779+`, `Unit::{GetAttack,GetDefense}:642–650`, `mapgrid.h:175–283`. Correct sparse sum of each hostile actor's accumulated seed-cell maximum; relaxation cannot increase a nonnegative maximum. Own HP/base-record stats, cargo correction, foreign labelled public-type estimates, no hidden live health. `ObservedThreatEstimate=42` is NOT certified actual MaximumThreat. Missing enemy intelligence fix is valid: detected empty is not real zero. **Residual integration gap:** contacted opponents currently always leave actual maximum unknown; no supported complete observed-policy handoff for those cases exists yet. Do not restore zero or acquire a hidden census to close it.
- **Connectivity:** `Cell::{CalcMovementType,InsertDBImprovement}:786+,913+`, `WrldCont::{NumberContinents,IsNewWater,ResetCanalsTunnels,IsNewLand,FindContinentSize}`, `wldgen.cpp::IsNextToWater:1195+`. Source ocean pass/actual-water city conduits/reset/land pass/sea-tunnel restore and per-city truncated average match the supported rectangular observer model. Ports do not recursively cascade through inland cities. Unknown/stale boundaries do not certify exact sizes; current bridges do not leak into remembered geography. Ordinary paid tunnel completion survives restart, unlike the former capability-only removal path. New topology is not native tunnel movement permission.
- **Demand custody:** cache derives only from admitted accepted/deferred-outcome ledger, retains old assessment/frontier provenance, and does not recompute from later unit counts. Value codecs/digests are not authority. Parent must bind cache replacement to deterministic capture in actor work; this is explicitly not completed by the value codec.
- **Complexity/cancellation:** no new validation-only dense map allocation; force/geography preparation scales with projected records, geometry enumeration with known cells; influence grids remain separately bounded. Recovery limits pages/facts per quantum and retains fixed-frontier continuation, rejects duplicates and missing known remainder. Existing million-cell sparse validation and 73-fact continuation tests pass. These are components, NOT whole-turn huge-map/complete native-game acceptance.

## Validation and artifacts

Review-authored regression file is untracked and intentionally RED; do not blindly merge it before fixes. Worker snapshot files remain untracked/exact. The source-review docs/checklist may be committed separately with the unchanged normal hook.

Environment for selected/actual-boundary runs:

```
CTP_ORIGINAL_AI_INSTALLATION=/home/justi/Projects/ctp-client/ctp2
CTP_AI_HISTORY_POSTGRES_DSN=<isolated-PostgreSQL16-DSN>
```

- `go test ./internal/gameplay/ai ./internal/gameplay/engine ./internal/gameplay/rules ./internal/gameplay/visibility ./internal/gameplay/service ./internal/game -run 'Test(EarlyCadence|StrategicCheckpoint|StrategicFrame|StrategicDemand|StrategicNative|NativeConnectivity|ControllerNeutral|AIOrdinaryBody|OrdinaryBody)' -count=1 -v` — PASS; `/tmp/ctp-source-review-baseline.log` (including actual PostgreSQL and selected installation).
- `go test ./internal/gameplay/ai -run '^TestSourceReviewEarlyCadence' -count=1 -v` — expected runtime RED for incomplete-facts finding; both queued-body dead-end witnesses PASS; `/tmp/ctp-source-review-early-red.log`.
- `go test ./internal/gameplay/ai -run '^TestSourceReviewEarlyCadenceRawDraft' -count=1 -v` — expected runtime RED for fabricated raw outcome; `/tmp/ctp-source-review-forged-red.log`.
- `go test ./... -count=1 -skip '^TestSourceReviewEarlyCadenceIncompleteSelectionIsBlockedNotError$'` — PASS before the later raw-forgery regression was added; `/tmp/ctp-source-review-all.log`. Validation-only local freeze was regenerated exactly to317 entries for five extracted worker production files, then both manifest/count were restored to da57ef8. No shared freeze delivery/change.
- `go test -race ./internal/gameplay/ai ./internal/gameplay/ai/retail ./internal/gameplay/engine ./internal/gameplay/rules ./internal/gameplay/visibility ./internal/gameplay/service ./internal/gameplay/store ./internal/game -count=1 -skip '^TestSourceReviewEarlyCadence(IncompleteSelectionIsBlockedNotError|RawDraftCannotMintQueuedBodyProof)$'` — PASS; `/tmp/ctp-source-review-race.log`. Both RED cases explicitly excluded, not claimed green.
- `go vet ./...` — PASS; `/tmp/ctp-source-review-vet.log`.

No source bug candidates/new flaw IDs proposed. No production GREEN/refactor is claimed for the independent RED regressions: this is a review-only lane; production changes require parent approval. Parent retains acceptance/publication. Recommended next step: address outcome provenance and incomplete-facts handling; resolve the documented mode/phase-age contract before activation; rerun REDs without skips and have the independent reviewer gate assess integration.
