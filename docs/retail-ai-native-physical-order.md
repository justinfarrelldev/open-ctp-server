# Ordinary native physical membership/order authority

## Source audit (append + STABLE removal, not tail swap)

- `gs/world/cellunitlist.cpp25`: append. `683Del`/`697DelIndex`:
  memmove-left stable deletion. `710KillList`: snapshot, reverse actual order.
- `ctp/civctp.dsp` includes `robot/aibackdoor` before `robotcom/backdoor`.
  Actual `robot/aibackdoor/dynarr.h393Insert` appends;
  `563Del` finds then calls `476DelIndex`, shifting left. The robotcom copy
  has the same stable removal. `UnitDynamicArray` inherits this implementation.
- `Player.cpp1134`: actual actor unit insert; `1376`: stable actor deletion.
  Cargo/space do NOT leave `m_all_units` merely by leaving the map.
- `UnitData.cpp998/1070`: cargo stable deletion followed by physical cell append;
  `2075/2121`: ownership transfer removes from old actor, appends to new actor,
  without reordering an unchanged cell. CellUnitList excludes transported units.

Birth ordinals would still be insufficient: leave/reenter appends to the cell
again. No global birth counter, tail-swap fiction or guessed ID order is used.
Separate source space/transit resolver chronology is NOT invented here; actor
membership retains off-map units and actual reentry callbacks update cells.

## Versioned canonical authority, not AI-private physics

`rules.NativePhysicalOrderVersion = "ctp2-source-physical-rosters-v1"`;
explicit optional `RuntimeRules.NativePhysicalOrderVersion`.
`State.NativePhysicalOrder *NativePhysicalOrderState` has version/pins and
sorted-key `Actors`, `Cells`, `Cargo` records. Each `UnitIDs` sequence is semantic
source mutable-array order. `Army.UnitIDs` remains the SOLE army cohort order;
fresh source groups use its optional source-order marker. No second army list.
Legacy omission keeps its old bytes, normalization and ID-sorted legacy armies.

Optional nil remains UNKNOWN even under the selected profile during real
participant construction: `ValidateState`/canonical decode are not execution or
history certificates. Getters and actual append/mutation helpers refuse unknown
selected authority; ordinary Apply cannot publish an event with missing selected
initialization. No native body may quietly use a legacy roster fallback.

## Exact fresh construction/callback contract

1. Actual participant identity and DIP canonical genesis (parent-owned).
2. `InitializeNativePhysicalOrder(state *State) error`: genuine0/0/turn1,
   zero units AND armies, every actual participant's canonical source birth at
   this exact frontier. Initializes empty authority, NEVER snapshot-backfills.
3. Each ACTUAL ordinary/fresh unit append, before sorting:
   `NativePhysicalUnitAppended(state,actualUnitID) error` reads its actual state.
4. Actual grouping preserves only canonical `Army.UnitIDs` input/callback order.
5. After all actual initial appends, own lifecycle baseline (separate producer,
   consuming physical authority, not becoming a physics authority).

For genuinely late identity/genesis birth:
`RegisterNativePhysicalActorBirth(state,actor) error` at THAT actual birth
frontier BEFORE own units append, never copied from an old identity or snapshot.
The driver owns these actual construction/late-birth call sites and complete
startup assertion (`PrepareSourcePhysicalRosters` must succeed before events).

`NativePhysicalUnitMutated(state,before Unit) error`: capture before at the
actual ordinary callback; reads after from SAME state. Stable remove/append for
move/load/unload/space, actor transfer append without stationary cell reorder.
`NativePhysicalUnitRemoving(state,actualUnitID) error`: immediately before real
removal, after actual reverse-cargo child removal. No resources/IDs/RNG/policy
permissions are granted. Ordinary callback sites cover movement, embark/debark,
gift/expel/escape/army displacement, production/ruin/barbarian appends, launch/
reentry and actual removal. Parent newer production/loss/capture/revolt bodies
must preserve these hooks at THEIR actual sites, not bypass their shared loss
pipeline or reconstruct history later. This component does not replace economy
GW final `CanEnter`/first-pass/readiness/resource mechanics.

Void legacy callback paths retain a noncanonical execution-frame error on hook
failure. Normal validation rejects that whole atomic command/turn; errors aren't
silently dropped, encoded as successful loss, or converted into crashes.

## Readers and observer boundary

- `SourceActorUnitRoster(state,actor) ([]string,error)` includes owned cargo/space.
- `SourceCellUnitRoster(state,tileID) ([]string,error)` includes physical on-map
  noncargo only. Empty is known ONLY with genuine complete initialized authority
  and an actual canonical tile; absent/unknown actor/carrier isn't empty.
- `SourceCargoUnitRoster(state,carrierID) ([]string,error)` reads real carrier order.
- **Batch consumers:** `PrepareSourcePhysicalRosters(state)` validates once;
  reader `.Actor`, `.Cell`, `.Cargo` avoid repeated world admission. Readers
  borrow the same-writer canonical frame; each returned slice is owned.
- `OwnNativePhysicalOrder(state,actor)` and Inspector equivalent return only
  that owner's current ordered IDs/own filtered cell/cargo membership, bound to
  game/player/pins/frontier. Own filtered cells NEVER prove complete foreign
  membership/absence. No foreign IDs/global hidden birth chronology is exposed.

## Demonstrated checkpoint / remaining integration

Executed RED missing APIs, RED real ordinary move with stale cell membership,
then GREEN source stable deletion/reentry vs birth/ID sorting; knownempty vs
unknown; genuine empty-only genesis, selected-nil construction vs execution;
actual production/late birth; human/AI ordinary grouping/movement/load/death;
owner transfer/filtered DTO ownership; strict wire/clone/restart/order identity;
noncanonical failure admission. Five affected packages full/race/vet pass.

This is not activation, private lifecycle completion, all45-family controller,
full economic/world source-phase implementation, locked historical identity,
replay-terminal or whole-turn huge-map acceptance. Actual constructor/deferred
DIP/economic integration and parent locked claims remain separately required.

### Concrete observer initializer available in this checkpoint

`InitializeNativeObserverLifecycle(state *State,actor string) error` now records
actual current-birth initial owned unit/source-army cohorts once, AFTER actual
append callbacks and BEFORE initial canonical sorting/history events. Canonical
`State.NativeObserverLifecycle` uses explicitly bounded baseline version
`ctp2-source-own-lifecycle-baseline-v1`; it is private immutable INITIAL evidence,
not a second physical order authority or completed future lifecycle journal.
`OwnNativeObserverLifecycleBaseline` returns only that actor's owned copy.
Actual loss does not rewrite initial history or imply baseline units still exist.
Produced/lost/group/transfer/end-turn lifecycle JOURNAL continuation is still
open; this checkpoint must not be relabelled as that journal's completion.

### Parent integrated review (cea0408 + b52e26e/40f2e5d/6f3a2e8)

The parent retains its stronger exact native identity/genesis/constructor/economy/timer/PW/early-history roots and actual generic physical removal journal. Dependency-only local extractions in older worker trees are not copied wholesale. SINGLE shared decoders/independent trace families remain intact.

Genuine additional runtime REDs found selected-but-missing physical authority silently falling back in ordinary removal, bulk army displacement and flooding. These paths (plus space-removal) now use nativePhysicalMutationEnabled and retain an error/reject rather than mutate via legacy ordering. Optional nil still decodes legitimately at preappend construction. `/tmp/ctp-native-physical-unknown-{removal,fallbacks}-red.log` and `...-fallbacks-green.log` distinguish the actual runtime defect from missing-API REDs.

Native prepared nuclear admission also borrowed mutable unit effects despite its immutable-snapshot contract. Parent RED mutates the caller's original effects after preparation; owned canonical cloning plus context checks keeps prepared decisions unchanged (`/tmp/ctp-native-nuke-ownership-{red,green}.log`). Preparation occurs once per bounded candidate search, not per-probe database reads.

Focused/full selected-installation plus actual TEMP PostgreSQL, six affected full race suites, vet and exact428-file freeze pass (`/tmp/ctp-native-physical-order-nuke-{all,race,vet}.log`, focused `...order-nuke-focused.log`). Normal unchanged hook required. This still does NOT close continuing lifecycle history, new allparticipant source turn callbacks, universal locked historical/source claims, all native bodies, full native games or huge-turn acceptance. The nuclear checkpoint's conservative approach-fuel bound remains explicitly temporary until the ready shared ordinary refuel/crash increment is integrated and reviewed.
Parent runtime RED/GREEN found selected-but-nil physical metadata could fall back
inside central removal/army displacement/flood/space-removal helpers, despite
constructor UNKNOWN being valid. Those branches now admit through
`nativePhysicalMutationEnabled` BEFORE choosing legacy/native mutation. Shared
fuel callback also refuses BEFORE debiting when selected physical authority is
unknown. Parent's prepared-nuclear ownership RED/GREEN is preserved: one owned
canonical clone when preparing, context recheck, NO per-Check/probe clone. These
are parent-owned review corrections, not relabelled as new lane discoveries.

### Continuing journal and current owner DTO increment

The separate explicitly versioned continuing journal and owner-only current
physical/semantic-army projection are now implemented; see
[actual lifecycle journal](retail-ai-native-lifecycle-journal.md). Initial baseline-v1
remains unchanged. New optional body army references require explicit
`physical_order_version`; old unselected bodies emit none. This does not close
source execution-frame, authenticated per-task replay/retirement, all45 effects or
whole-controller/native-game acceptance.
