# Original execution-order admission and public pins

Retail goal execution needs the actual referenced Order records (gold, move, range, target/unit pretests), not just existence of order IDs. `CompileOriginalOrders` admits these against the exact supplied original `gs/newdb/order.cdb`, separately embedded under `data/original-orders/`. Existing six-schema original-AI catalog digest/hash is unchanged.

The parser reuses the Go-only closed original-schema lexer/field/type/presence machinery. It retains source record/field order, constructor zero defaults and absent range versus present0, validates original flags/int32 coefficients, rejects duplicate IDs/singletons, unknown post-retail fields and malformed/oversized input, and never generates/compiles new C++ code. `ProjectOriginalOrders` revalidates typed catalog envelopes, canonical field shapes and semantic nonnegative coefficients before exposing public policy. Raw UI metadata remains in the source catalog. Icon/localization identity syntax is checked; external UI-resource/authenticity closure is explicitly not claimed as AI authority.

`RuntimeOrderDefinition` preserves native ordinal, ID/event, coefficients, optional range, target/unit flags and source teleport/target/UI-hidden presence. Ordinary runtime rule pins carry optional `OrderSchemaVersion`, source SHA and the owned order array. Unknown schemas, malformed coefficients/event names, non-native ordinal sequences and unknown/repeated flags fail admission. Runtime clone/cache reads own nested flags/range pointers. The ordinary viewer RulesProjection exposes the same public data to humans and AI, not private foreign state; independent projection mutation cannot alter other viewers or immutable pins.

## Explicit new import, not legacy fallback

The bundled post-retail Orders.txt includes **UnitPretest_CanUpgrade**, absent from original order.cdb. Strict original admission rejects it; expanding the original schema or dropping the flag would be false parity. An initial automatic legacy-loader read exposed this compatibility problem; the implementation now deliberately separates paths:

- Existing `LoadRetailRulesFromDirectory` and normal `import-rules --retail` do not read/upgrade execution-order metadata.
- Explicit `LoadRetailRulesWithOriginalOrders` / `import-rules --retail --original-orders` requires the original order catalog and fails on missing/malformed/extended input. No silent fallback.
- Absent legacy order metadata remains absent and byte/hash-compatible. New explicitly imported metadata gets a distinct ordinary immutable rules hash; no saved policy is migrated or activated.

Example (read-only caller-selected installation):

```sh
go run ./cmd/import-rules --retail --original-orders \
  --data-dir "$CTPCLIENT/ctp2/ctp2_data/default/gamedata" --format definitions
```

## Source and acceptance evidence

Embedded schema SHA256 `f47645841795046fb7ddca2a2d5e6093ad7efd05e92682e754b2f0b9008573db`; source bytes are protected from Git newline conversion. Always-run tests pin the digest and compare local source when present. Independent vendor verification remains deferred.

Opt-in selected installation (`CTP_ORIGINAL_AI_INSTALLATION`): Orders.txt16271 bytes, SHA256 `c126042aeb3446beb03207c372bbce0e757d381c964d7cefe389fbd5405cde02`,45 records. Literal native ordinal0 MOVE has gold0/move100/**empty EventName**, absent range and GLHidden; ordinal28 FRANCHISE has gold250/move100/range1. Empty move/attack event names are native special cases, not permission to invent arbitrary ordinary event handlers. These assertions identify a cohort, not vendor authenticity or behavioral trace equivalence.

Missing-API REDs `/tmp/ctp-retail-ai-original-orders{,-runtime,-explicit,-viewer}-red.log`; CLI behavior RED `...-cli-red.log`. GREEN/review `/tmp/ctp-retail-ai-original-orders{,-runtime,-cli,-viewer}-green.log`, `...-installation.log`, `...-review.log`. Tests cover closed fields/flags, count/identity/int bounds, strict separate legacy paths, actual selected import and CLI, canonical typed projection/ownership, schema/raw source digests and real public viewer/cache isolation.

Source schema review also completed admitted Goal target masks Border/Random (GOAL_PATROL/GOAL_WANDER) and owner Self. These retain native generic validity/completion branches; Self does not become foreign regard. Missing-flag RED `/tmp/ctp-retail-ai-goal-schema-targets-red.log`, GREEN `...-green.log`.

## Still required

Pinned goal-to-order closure/binding, authoritative target/army/legality producers, complete ordinary command mappings/task bodies (including rally/transport/air/special/space), source call cadence, durable whole-controller memory and activated supported new games remain unfinished. This import/profile layer does not complete the controller or whole-game/huge-map acceptance.
