# Actual source actor-army array and singleton callbacks

Fresh explicit `RuntimeRules.NativeArmyRosterVersion =
"ctp2-source-actor-armies-v1"` requires physical-rosters-v1. Separate optional
`State.NativeArmyRoster{Version,RulesHash,CatalogHash,Actors[]{PlayerID,ArmyIDs[]}}`
preserves old physical-v1 bytes. Record keys sort ONLY for transport; ArmyIDs
retain actual Player.m_all_armies encounter order. Army.UnitIDs remains the SOLE
member authority. There is no AI-private physics, global ordering counter, snapshot
hydration or per-unit lifetime token.

## Exact ordinary API

- `InitializeNativeArmyRoster(*State) error`: genuine0/0/turn1, physical authority
  initialized, all actual participant births, BEFORE ANY units/groups.
- `RegisterNativeArmyRosterActorBirth(*State,actor) error`: actual late birth AFTER
  physical actor registration, BEFORE that actor's units/groups; no backfill.
- `SourceActorArmyRoster(State,actor)([]string,error)` and
  `PrepareSourceActorArmyRosters(State)` /reader `.Actor(actor)` own each returned
  slice, distinguish knownempty from UNKNOWN, validate complete actual canonical
  army/member/owner closure. Prepared reader borrows one same-writer frame only.
- Existing `NativePhysicalUnitAppended(state,id,sourceSeed ...string)` now creates
  an ACTUAL selected singleton army, not a virtual alias. Genuine participant
  constructor appends may omit seed and use actual source append slot; production
  passes its actual queue EntryID, city disband/ruin/barbarian callbacks pass their
  real source seed. Other late seedless callbacks fail; queries/load never mint.
- Actual ordinary create/join may detach selected singleton source groups; user
  UNGROUP creates a new singleton only for multigroup members. Internal detach for
  load/death/transfer does NOT create a fake intermediate army. Accepted unload
  and new owner acquisition append a real singleton. Source orbital Launch retains
  an existing singleton, splitting only a multigroup actor. InSpace is NOT wormhole.
- Actual create appends its new source array entry BEFORE member insert prefixes;
  actual last-member detach stable-deletes its empty army BEFORE same-ID reuse.
  Production/ruin/barbarian use the same append kernel; normal death and flood
  pruning preserve the same deletion hook. Selected nil is constructor UNKNOWN,
  never a legacy/sorted execution fallback.

`native-army:<sha256>` is a server-reserved ordinary OBJECT identity namespace,
NOT historical proof or permission. Hash inputs bind actual game/pins/unit/role,
real birth seed or actual ordinary CommandID and ORIGINAL canonical revision/event
frontier plus actual journal frontier/callback occurrence. Ordering comes ONLY
from callback append/delete, NEVER hashes/IDs. Collisions reject before ID mint;
no external Sources.IDs debit or extra RNG is introduced. Existing transient trace
owns actual per-body command/occurrence metadata and deep-copies it in trials.
Rejected/stale/probe trials publish neither armies, arrays, journal nor IDs.

## Source and TDD

Read Player.cpp::InsertUnitReference1134/GetNewArmy/AddArmy1242/RemoveArmy1273,
actual DynamicArray::DelIndex, UnitData::SetIsInTransport4979/CreateOwnArmy5171,
ArmyData::Launch3550 and MilitaryReadiness::KillUnitsOverBudget215–334. Readiness
iterates REAL actor armies then Army.UnitIDs, not actor unit order. Source cargo
leaves its army; wormhole does not. Orbital Launch is separate from wormhole.

Missing API compile RED: `/tmp/ctp-native-army-roster-api-red.log`. Actual runtime
RED showed missing singleton construction and selected-nil legacy fallback:
`/tmp/ctp-native-army-roster-singleton-red.log`. Getter review runtime RED found
missing/duplicate member closure certification and is fixed. Actual Human/AI ×
sequential/simultaneous/hybrid group/ungroup/death canonical-restart bodies pass.
Source[Z,A] survives canonical Army key sorting[A,Z]. Cargo detach/unload, death
without phantom singleton, reserved names, collision/reused caller identities,
closed wire/deep ownership/unknown legacy and failed trial rollback pass.
Fixture corrections (foreign player needed a survivor to avoid real domination;
whole-state JSONB RawMessage key reformatting) are NOT original/port defects.

Actual TEMP-only PostgreSQL32794, one connection: every ordinary group/ungroup/
death body round-trips through JSONB. Exact source ArmyIDs and semantic complete
canonical authority survive each restart. Raw Rules.Definitions object key order
is JSONB formatting, not an army-order claim. Existing real history/gateway source
acceptance remains separate; this test is not the entire production submit SQL.

Full selected staged suite, affected actual-PG race, vet, exact temporary freeze
and unchanged normal-hook results are recorded with the atomic commit. Original
pending5/native-registry WIP stays preserved and unstaged. Parent must wire the
initializer/late registration into actual constructor and consume exact source
armies in readiness; no old save is migrated. Full source support/upkeep, actual
wormhole entry/exit producer, all40/45 bodies, genericV2 authenticated claims/root,
source callback graph, native games and huge-turn acceptance remain OPEN. This
checkpoint is ordinary shared physics, not full scheduler/controller completion.

Exact staged INDEX snapshot passed selected `go test ./...`, six affected actual
TEMP-PG `-race` packages and `go vet ./...`; temporary freeze408. Logs:
`/tmp/ctp-strategic-army-index-{all,race,vet}.log`, all exit0. Both actual shared
freeze files remain their original hashes; normal hook is unchanged. Constructor
must select profile explicitly and initialize before starter unit callbacks.

## Parent integrated ordinary construction review

Parent integrates0e3254a/a2e5488/41217c5 while retaining all actual source-frame/context/preflight-denial, environment/root-envelope, fuel, identity/genesis and independent observation families. A genuine four-mode native-game constructor RED exposed absent source army initialization plus legacy manually attached starter armies. The real constructor now initializes the empty actor-army array before ANY starter append, lets the SINGLE shared singleton kernel create each actual army, and initializes continuing lifecycle baselines only AFTER the genuine initial cohort. Old unselected starter IDs/bytes are unchanged.

A second real constructor RED showed singleton object bookkeeping manufactured a command trace during genuine initial construction and thereby failed the existing strict fresh ordinary-history initializer. Unique genuine participant-append slots now need no command occurrence trace; ordinary commands retain their real deep-owned occurrence map. No initialization guard was weakened or actual observation erased. The old collision fixture assumed a constructor trace existed; it now tests the genuine zero occurrence/nil trace and still rejects exact actual object-ID collisions without state mutation.

Actual ordinary ruin late-birth RED also required source actor-army registration AFTER physical actor registration and continuing baseline capture AFTER real initial barbarian appends. It now preserves true late metadata9/revision42/sequence71, actual source singleton/cargo/transit authority and canonical restart. This is not snapshot hydration. Evidence: internal/game/native_physical_startup_review_test.go, engine/native_physical_late_birth_review_test.go; `/tmp/ctp-native-physical-{startup-parent-runtime-red,startup-parent-green,late-birth-parent-red,late-birth-parent-green}.log`.

Full selected-installation/actual TEMP PostgreSQL, NINE full affected race suites and vet pass (`/tmp/ctp-native-queue-army-transit-parent-{all-final,race-final,vet-final}.log`), exact471-file freeze, unchanged normal hook. A separate genuine-singleton founding/advertisement refusal was found by the continuing scheduler worker; its ready correction remains an integration dependency, not a fixture excuse. Full45 ordinary-body/advertisement guards, source support ledger/HP/source-round/event frontier, genericV2 authenticated claims, source death/EOP/callback graph and native games/huge-turn gates remain OPEN. No default activation or full controller parity claim.
