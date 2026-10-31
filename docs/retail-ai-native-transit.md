# Native unit transit flag: actual fresh births, no orbital substitution

Fresh explicit `RuntimeRules.NativeTransitVersion = "ctp2-source-unit-transit-v1"`
requires actual physical-rosters-v1. `Unit.NativeTransit *NativeUnitTransit` has
closed `Version` /explicit `InWormhole bool`. Old nil is UNKNOWN and omitted;
normalization, load, upgrade and queries never invent false. Actual unit append
initializes false BEFORE physical actor/cell insertion. The same actual append
serves genuine constructor, ordinary production, city disband, ruin and barbarian
births, for both controllers. Existing marker survives type/owner/orbital changes.
No public bool setter, unit lifetime token, source-phase permission or AI grant.

`SourceUnitInWormhole(State, actualUnitID)(bool,error)` reads the actual pinned
canonical source bit. Missing is an error, never false. Readiness's prepared loop
may read the same validated typed field directly; do not repeatedly compile rules
or scan all units per member. Owner-only projection returns an owned pointer;
foreign current/fog/remembered observations never receive the private flag.
Known actual transit through an unsupported legacy portal fails ordinary physical
preflight without body effects/RNG/IDs, rather than being treated as orbital or
silently executing on-map. There is no fake successful CheckEnter/Exit adapter.

## Audited source condition, not a guessed unreachable feature

- `UnitData.cpp493` sets IN_WORMHOLE ONLY after actual `g_wormhole->CheckEnter`.
  `ExitWormhole5223` clears it. Those operations retain army membership. Source
  `Readiness.cpp249` excludes this exact bit, NOT IN_SPACE or SpaceDomain.
- `ArmyData::Launch3550` splits only multigroup actors; singleton orbital armies
  remain. `unitevent.cpp603` sets the DISTINCT IN_SPACE flag.
- Complete supplied-source search: fresh gameinit.cpp1232/1868 sets g_wormhole=NULL.
  The only local `new Wormhole(archive)` is gameinit.cpp1861 under loadEverything,
  save version<55 AND stored wormholeExists. Version>=55 resets NULL. The only
  other creation is `net/general/net_endgame.cpp125` importing an existing host
  synchronization packet; no ordinary fresh host creation call was found.
- `Wormhole::BeginTurn` active path kills stored recovered probes. Its delayed
  return/Exit branch is `#if 0` (Wormhole.cpp145+). This is legacy archive/network
  synchronization gating, not evidence inferred from the server lacking a model.

Actual legacy portal world import/entry/exit mechanics remain UNAVAILABLE. Parent
owns final supported-new-game versus legacy-import scope admission from this
source evidence. A future actual portal producer must implement normal world
object/CheckEnter/physical cell removal/army retention/callbacks; a frame alone
cannot set the bit. This marker checkpoint does NOT claim that producer complete.

## TDD and validation

Missing API compile RED `/tmp/ctp-native-transit-api-red.log`; actual birth false,
old nil unknown, closed primitive/version/null/duplicate/case aliases, deep-owned
canonical clone, orbital !=wormhole and unavailable-body rollback tests pass.
Actual projection foreign-private-bit changes leave viewer bytes unchanged;
returned owner pointers do not alias. Actual TEMP-only PostgreSQL army-body test
now also round-trips every unit's genuine false flag after EACH group/ungroup/death
body. JSONB semantic canonical authority/order remains exact; no user tables.

Full selected staged repository/affected actual-PG race/vet/exact temporary freeze
and unchanged normal hook are recorded with the atomic commit. No original assets,
client, shared primary checklist/freeze or original pending5/registry WIP changed.
All40/45 native bodies/genericV2 authenticated task replay/root/source callbacks,
actual native fullgames and huge-turn acceptance remain OPEN. No activation claim.

Exact staged INDEX snapshot passed selected `go test ./...`, six affected actual
TEMP-PG `-race` packages and `go vet ./...`; temporary freeze410. Logs:
`/tmp/ctp-strategic-transit-index-{all,race,vet}.log`, all exit0. Both actual shared
freeze files retain original hashes; unchanged normal hook used at commit.
