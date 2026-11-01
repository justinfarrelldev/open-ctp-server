# Retained source cell environment read

The approved `SourceCellEnvironment(State,tileID)` reads the actual retained
`Tile.NativeEnvironment` by value. Missing cache/profile/tile stays UNKNOWN; known
zero remains zero. It does not run CalcMovementType, reconstruct from domain or
improvements, mint history or certify incoming-army/site permission. The internal
prepared form uses the same admitted runtime/tile snapshot, without per-candidate
world reads or rule compilation. Trade-route membership is irrelevant to this
read of already retained Land/Water/Mountain/Space bits.

Dependency extraction: parent c61c2d9's COMPLETE source_cell_environment.go
(type/closed decoder/current callbacks/fresh-world preparation/strong repeated
`tiles` envelope guard), narrow Tile field/ValidateState/decode/owned-clone hooks,
and the exact nativeCurrentOverlayEffect helper only. No whole world/economy/game/
root is imported. Parent already owns these dependencies; only the getter/test
and this evidence/checklist increment are new lane work. Actual world constructor
activation/PW/ecology callback dispatch remain parent/467-owned, not newly claimed.
Backup before extraction: /tmp/ctp-strategic-before-source-env-recovery/roots-wip.tar.

Source reviewed: World.h378 EnvIsWater includes Sea OR ShallowWater; WrlEnv.cpp118
EnvIsLand,140 EnvIsSpace,403 EnvIsMountain test actual retained environment bits.
UnitData.cpp1530/1746 uses these predicates for Settle; domain/CanSettle order
ability and CanPerformSpecialAction cannot substitute for the actual unit body.
The approved grouped founding raw profile/source-first member selection remains
in implementation, not delivered by this getter. Full40/45/genericV2/history-root/
source-callback/native games/whole-turn9800 scope remains OPEN.

TDD: missing dependency/API compile RED in
/tmp/ctp-strategic-env-getter-api-red.log; the undefined executionClone test helper
was a fixture typo, corrected to the actual normalization clone, NOT a mechanics
RED. After narrow dependency extraction, the OWN API-only compile RED is
/tmp/ctp-strategic-env-getter-own-api-red.log. GREEN is
/tmp/ctp-strategic-env-getter-first.log. Tests use real CalcMovementType callbacks
on explicit pinned raw terrain and actual source conversion cache mutation; they
prove current retained water/cleared canal despite base land identity, independent
zero/missing/malformed state, no query mutation, copied outputs, canonical restart,
trial ownership and strong repeated-root envelope admission. This is NOT full
world constructor or whole-controller evidence. Selected engine full tests with
actual TEMP-only PostgreSQL pass (/tmp/ctp-strategic-env-engine.log). Exact-index
full/race/vet results and normal unchanged hook are recorded with the commit;
shared freeze originals and unfinished9 WIP are preserved.

Fresh recovery validation: exact staged index snapshot (excluding the unfinished
nine WIP files) passed selected `go test ./... -count=1`, full six affected
actual-TEMP-PG `-race` suites and `go vet ./...`. Exact temporary420 inventory was
confined to the persistent snapshot; BOTH real freeze originals remain byte-identical.
Logs: persistent `strategic/logs/recovered-env-{all,race,vet}.log`, all exit0.
No source world constructor/PW callbacks were imported or claimed by this read API.

Direct parent integration retains the already stronger movement/health/world/transit and repeated-root guards, and reuses the parent's existing `nativeCurrentOverlayEffect` rather than importing a second implementation. The repeated-envelope getter fixture is retained under a distinct test name alongside the parent's original regression. Focused reads, full selected repository/actual TEMP PostgreSQL, six full affected races, vet and exact502-entry freeze pass (`/home/justi/Projects/ctp-ai-parity-recovery/env-getter-parent-{focused,all,race,vet}.log`). Duplicate names encountered during integration were compile conflicts, not source mechanics failures. Existing `/tmp` evidence above is historical; the new parent logs are persistent.
