# Shared native embassy order body

## Source and AI-045 exclusion

`ArmyData::EstablishEmbassy` (2558+) checks capability, an adjacent foreign city, peace and active CloseEmbassies protection. The source queues its unit event without AddSpecialActionUsed; `Unit::EstablishEmbassy`, the unit event and `UnitData::EstablishEmbassy` do not restore that marker. Generic ExecuteOrder therefore cannot debit the declared Move100 or clear/set the acting FIRST_MOVE/used-special flags. AI-045 excludes this missing callback debit.

The new explicitly bound ordinary `establish-embassy` body uses its own admitted ORDER_ESTABLISH_EMBASSY/EstablishEmbassyOrder record, pays that single record's Gold/Move, checks actual native ALL-top-level readiness, and establishes actual ordinary embassy rights. Current cost threshold and order Move remain separate. Native peace validation is enforced without changing old unbound pins. Own/absent/distant cities, close-embassies wonders, already effective embassies and invalid actor abilities retain shared authority checks. Cargo/fuel-limited variants remain explicitly unsupported rather than gaining resource advantages.

## Explicit binding compatibility

Bindings are per command, not implicit in a version flag. The current closed table supports embassy and flat party independently. An existing v1 party-only saved table keeps its old embassy semantics; an embassy-only table does not activate native party costs. New explicit original imports produce bindings in source order. The selected installation CLI shows embassy then party. Unsupported/missing/duplicate/mismatched mappings reject rather than borrowing record0 (AI-044).

Price lookup validates the complete tiny pinned table without allocating a per-query map/slice or using a mutable global cache; the allocation-scaling runtime RED is fixed. Source raw party maximum agreement still gates only the party binding, not embassy support.

The viewer uses the same individual binding/price/readiness/known-war rules, including native FIRST_MOVE zero-MP allowance only for bound bodies. Other legacy actions do not gain that allowance. Existing unbound free-gold/100MP embassy behavior and legacy advertisements are preserved.

## Verification

- Source-first runtime RED -> GREEN: two independent command bindings and exact party-only/embassy-only compatibility.
- Ordinary human/AI native embassy acceptance with custom declared Gold40/Move200 checks one debit, actual relation, native used-special/FIRST_MOVE and restart/RNG equality. The released profile is Gold0/Move100. Native war/unfunded/spent/unknown actors reject with no partial effects. Legacy prices remain unchanged.
- Viewer runtime RED -> GREEN for native fee, peace, readiness and zero-MP allowance; party regression cases remain green.
- Actual compiled rules -> owner viewer -> source order pretest -> ordinary embassy command -> canonical restart -> actual newly authorized embassy intelligence rights and fresh NO_MOVEMENT/ALL-readiness false. Actor movement300 becomes200; gold stays1000 for the actual released free-gold record; stale pre-action target contexts reject.
- Binding lookup has zero allocations in both-body query regression; malformed mapping and strict version/shape tests retain closure.

This closes the scoped shared embassy body and AI-045 debit exclusion. Full source diplomacy history/proposals/reactions, task persistence/orchestration, remaining native event bodies, cargo/fuel/space execution, complete-game acceptance and controller activation remain unchecked. Independent original-binary traces remain deferred.
