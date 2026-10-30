# Versioned owned queue observation (read-only dependency)

This is NOT a body outcome, AI activation, a complete scheduler, or proof that a physical task finished. Management timing is separate GREEN07a8675;4196080 remains immutable. Parent-approved exact inspector-context dependency7bcd3fa imports only ca5b21f inspection.go/context test; do not reland that dependency.

## Exact API / scope

- `engine.OwnCommandQueueVersion = "ctp2-owned-command-queue-v1"`; `MaxOwnCommandQueueBytes = 8<<20`.
- `(*engine.Inspector).OwnCommandQueue(ctx context.Context, actor string) (*engine.OwnCommandQueueObservation, error)`.
- DTO: Version string; GameID int64; PlayerID, RulesHash, CatalogHash strings; Revision, Sequence int64; Turn int; Complete bool; CommandIDs []string. JSON spelling is ordinary snake_case (`command_ids`, `catalog_hash`, etc.).
- `visibility.Projection.OwnCommandQueue *engine.OwnCommandQueueObservation`, JSON `own_command_queue,omitempty`.
- `visibility.ProjectContext(ctx context.Context, state engine.State, playerID string) (visibility.Projection,error)`; existing Project delegates with Background.

Readonly metadata is exposed only under the explicit fresh strict419 `AIControl.EvidenceVerificationVersion` profile. No second canonical flag or save migration. The DTO has its OWN closed version and exact game/actor/rules/catalog/revision/event-sequence/turn scope. Nil/legacy profiles expose nothing; humans and AI can see the same own-queue metadata in the selected game profile.

The snapshot filters actual canonical Policy.Queue by actor BEFORE collecting data, returns owned sorted exact IDs, never payloads, foreign IDs, an AI brain field or a global pending census. Known complete empty IDs are an empty array. Unknown legacy IDs, duplicates or a conservatively oversized result return Complete=false with no partial IDs; an oversized header is unavailable/nil. Conservative JSON escaping accounting bounds returned bytes; no truncation while claiming COMPLETE. Nil contexts fail; canceled scans return no snapshot. Major output loops and inspector preparation check context. Existing synchronous sight/planning/helper operations are not all preemptible; do NOT claim whole-projection cancellation from this seam alone. Parent owns wiring actual AI read context to ProjectContext.

## Interpretation / authority

Missing, stale, wrong-version, wrong-scope, incomplete or oversized metadata is UNKNOWN, never complete empty. Snapshot absence of a token means only that token is absent from the CURRENT POLICY QUEUE. No body success/failure, result/effect turn, receipt, production insertion, grant, RNG outcome, movement/group/load completion or live physical task completion follows from it. Physical work may remain in movement orders, units, jobs/overlays or other authoritative stores.

For the separately approved closed scalar early requests ONLY, pinned ordinary drain semantics can establish non-executability from exact current queue absence (including hybrid same-global-turn conflict after drain). The forthcoming v2 final verifier MUST independently check the actual old canonical Policy.Queue in the original locked command CAS; caller-built public DTOs are not authority. Missing historical outcomes remain UNKNOWN, not inferred successes. This readonly checkpoint implements NO retirement claims/archive parser yet.

Scheduler lane owns any separate explicit-profile physical advertisement/cohort pending guard change. This lane changes no physical advertisements. Existing queued-management advertisements remain only the immediate approved family from07a8675.

## TDD / validation

- Missing-API compile RED executed for owned queue getter/version/bound (`/tmp/ctp-own-queue-red.log`) and ProjectContext/public DTO (`/tmp/ctp-own-queue-projection-red.log`).
- GREEN tests cover strict-only selection, exact identity/frontier, both controller roles, sorted deep ownership, foreign ID/payload canaries, nil/canceled context, cancellation INSIDE bounded queue scan, oversized IDs, duplicate/unknown IDs, legacy omission and ProjectContext privacy.
- Existing management tests remain GREEN. Full `go test ./... -count=1`, affected seven-package race run and `go vet ./...` passed with selected installation +actual PG16 DSN. Exact temporary freeze331; both shared files restored byte-for-byte. Logs `/tmp/ctp-own-queue-{all-green,race-green,vet-green}.log`. No source assets, client, hooks, shared permanent freeze/count/main checklist/audit are edited.

At this readonly checkpoint, V2 API RED independently executed (`/tmp/ctp-reconciliation-api-red.log`); its test was temporarily held outside source only to check/commit this independent dependency GREEN, then immediately restored. The subsequent V2 implementation and full authority/PG evidence are now documented separately in `docs/retail-ai-early-reconciliation.md`; none was included in444957d.
