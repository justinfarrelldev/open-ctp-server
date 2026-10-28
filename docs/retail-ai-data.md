# Original CTP2 AI data admission

## Status and scope

This batch adds a **Go-only**, explicit data-admission path for the AI rewrite. It does not replace the running heuristic controller, switch saved games, change their rules hashes or remove all existing difficulty advantages. Full controller/visibility/diplomacy/persistence work remains open in [the rewrite checklist](../plans/checklists/retail-ai-rewrite.md).

The distinction between schema compatibility and authentic retail values is essential: the local directory named `ctp2_released_game` contains AI files explicitly modified by the Apolyton project after retail. For example, Goals contains changes dated 2008, strategies describes 2005–2009 changes, and BuildListSequences describes a 2019 change. The supplied original `goal.cdb` does not define `UnGroupFirst`, `InVisionRangeBonus` or `ConnectionBoni`. `personalities.txt` likewise contains newer strategy fields. Do not use these files to invent vanilla strategy-value goldens.

A distinct original-schema client installation has since been found and admitted read-only (12 files/173 records). Its selected-data hash/defaults are now explicitly tested; provenance and executable-trace limitations are recorded in [the reference-installation investigation](retail-ai-reference-installation.md). The server's modified cohort remains rejected. Admission of this second cohort is not vendor authentication or full policy parity.

## Implemented

- Exact, test-digest-pinned copies of the six original `.cdb` schemas, consumed by Go's embedded-schema reader. These are schema data, not new C++ implementation code.
- All 12 schema record types: unit/building/wonder/advance/improvement lists, build-list sequences, goals, strategies, personalities, diplomacy, proposals and threats.
- Schema-arity parsing, including multiple fields on one line, repeated ordered arrays, bit groups, typed optional fields, nested structs and source numeric/token syntax. Explicit zero and omission remain distinguishable.
- Closed internal references, explicit external game-reference tables, case-insensitive identifier lookup, record-order preservation, inheritance cardinality and cycle rejection.
- Owned results and defensive record lookup; bounded read-only file loading; version/schema digest/source-byte digests and deterministic canonical JSON/content hash.
- Strict replay admission: unknown fields/schema versions, noncanonical encodings, broken references, malformed values and invalid digests fail closed. Source checksums identify supplied bytes, not retail authenticity or a trusted signature.
- Typed source-order GoalElement access and source-exact multiplication/floor/flag behavior, with documented safe rejection of non-finite or out-of-range signed-16-bit results. In-range negative limits remain negative, as retail allows.
- `cmd/import-ai`, an explicit offline importer. Existing `cmd/import-rules` and live server policy are unchanged.

The names-only adapter reads seven game catalog identities, including Orders, to establish reference closure. It does **not** certify those catalogs' gameplay values, resolve StringId text or implement the orders. `interactions.txt` is design prose, not an omitted record table; `diplomacy-test.txt` is not the production policy table.

## Offline use

Supply your own unmodified installation paths explicitly:

```sh
go run ./cmd/import-ai \
  --game-data-dir /path/to/installation/ctp2_data/default/gamedata \
  --ai-data-dir /path/to/installation/ctp2_data/default/aidata

# Export the canonical catalog instead of its identity:
go run ./cmd/import-ai \
  --game-data-dir /path/to/installation/ctp2_data/default/gamedata \
  --ai-data-dir /path/to/installation/ctp2_data/default/aidata \
  --format catalog
```

The identity includes `schema_version`, `schema_sha256`, `content_hash`, file count and record count. No authentication/game/session/database is involved, no input file is written and no fallback installation is selected. No partial stdout is emitted when admission fails. Catalog export is not a command to activate it in existing games.

A read-only invocation against the available local installation correctly failed with zero stdout:

```text
Goals.txt:38: unsupported original AI field "UnGroupFirst"
```

## Test-first and review evidence

Initial new-API tests failed to compile because the catalog/schema/limit APIs did not exist. This is **compile-time RED**, not a claim of hundreds of independent observed runtime failures. After implementation, source review found seven lexical forms incorrectly accepted; each failed a newly written regression before correction (scientific/leading-dot/plus-prefixed source numbers, plus-prefixed record count, underscore-leading names and multiline strings). Canonical string admission and signed-floor regressions also reproduced failures before their fixes.

Tests justify their purpose and source. They cover every original schema field/nested field with successful retention and invalid type/shape cases; source schema digests; reference/inheritance closure; ordered arrays; source hashes; canonical round trips/tampering; ownership; explicit directories; command failures and source-file immutability. The arithmetic suite uses **384 literal Go expected outcomes**, plus signed/range boundaries. The literal expectations are not computed by the implementation under test. There is no new C++ file, compiler dependency, generated binary oracle or non-Go test program.

These fixtures are source-justified tests, **not an independently executed retail-game oracle**, exhaustive decision-policy acceptance, or proof that the supplied installation's values are vanilla. No claim of complete turn-by-turn parity follows from their number.

Source/deviation audit: [RETAIL_CTP2_AI_FLAWS.md](../RETAIL_CTP2_AI_FLAWS.md), including unsafe goal-limit narrowing, mismatched strategy-array deletion and the separate data-provenance hazard. Strategy inheritance is validated for closure/cycles. The separate [static composition API](retail-ai-composition.md) now implements source-specific Strategy/Diplomacy merge semantics; `StrategyGoals` intentionally still returns only that record's own elements. Persistent selection of Diplomat's active strategy stack remains unimplemented.

The full `go test ./...` suite, relevant race suites, `go vet ./...`, the exact 133-file freeze inventory and the unchanged normal hook passed. No hook, import guard or coverage threshold was weakened. Raw imported `.cdb` fixtures retain their exact original CRLF/trailing-space bytes through narrowly scoped Git attributes; digest tests, rather than whitespace normalization, protect that reference material. Temporary full-suite/race/vet evidence is `/tmp/ctp-original-ai-final-{all-tests,race,vet}.log`.

Temporary RED evidence logs are `/tmp/ctp-original-ai-data-red.log`, `/tmp/ctp-original-ai-import-red.log`, `/tmp/ctp-original-ai-lexer-red.log`, `/tmp/ctp-original-ai-canonical-string-red.log` and `/tmp/ctp-original-ai-signed-floor-red.log`. No live-game mutation or CTP2 asset modification was used to obtain these results.
