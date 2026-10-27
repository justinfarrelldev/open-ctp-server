# Original AI strategy composition

`rules.NewOriginalAIProgram` validates and owns an indexed original-schema catalog. It provides static `Strategy(base, orderedOverlays)` and `Diplomacy(id)` composition, not a running AI controller. Input catalog identity is preserved; existing save pins/imports and heuristic decisions do not change.

## Source semantics

Reference root: `ctp2/ctp2_source_code/ctp2_code/`.

- `ai/diplomacy/diplomat.cpp`: `SetStrategy` recursively copies the root before child merges. `MergeStrategy` merges each overlay's ancestor chain in caller order. `ChangeDiplomacy` similarly composes diplomacy inheritance.
- `gs/newdb/{StrategyRecord,DiplomacyRecord}.cpp`: generated `Merge` methods, rather than generic map/deep merging, define updates.
- Government arrays grow for longer input; shorter input overwrites a prefix and retains the old tail.
- Goal/build-list/proposal structs replace matching existing slots. New keys do not append.
- Slider/pop-assignment equality returns false in the supplied generated headers; their overlays do not replace existing slots.
- Optional scalar/whole-struct values update without OR-ing the destination presence flags. A value can therefore change internally while its accessor still reports absent. Accessors here return explicit absence, never an undefined out-parameter.
- Bit groups replace independently when supplied; non-Bit improvement-list references are not merged.
- Replaced structs use the incoming constructor defaults. Omitted required numeric members become zero, not stale values inherited from the replaced struct; omitted optional members remain absent.

Returned arrays/blocks/goal elements are defensive copies. Multiple callers can compose/read the same program without sharing mutable effective records. Construction/canonical reconstruction verifies the graph and preserves content identity; composition does not read world state, consume RNG or perform IO.

## Evidence and limits

`original_ai_program_test.go` states source and purpose for inheritance/ordered overlays, government shrink/growth, keyed replacement, defaults/presence, diplomacy, ownership, concurrent reads, reconstruction and error cases. Tests were written before the API; missing symbols produced compile-time RED (`/tmp/ctp-retail-ai-composition-red.log`), then the suite passed. Already-passing cases were not deliberately broken.

This implements static composition, **not** persistent selection of the active strategy stack, personalities/diplomatic events, the full scheduler or policy activation. `OriginalAICatalog.StrategyGoals` intentionally continues returning only a record's own goals; effective composition is a separate API. Synthetic schema-compatible catalog values are not authenticated vanilla installation data or an independently executed retail trace oracle.
