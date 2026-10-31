# Native ordinary nuclear flight intent — integration contract

## Source and deliberate adaptation

Reviewed `Diplomat::TargetNuclearAttack` (diplomat.cpp5200),
`unitutil_ExecuteMadLaunch` (unitutil.cpp230), `MADLaunchEvent` (unitevent.cpp562),
`ArmyData::CheckSpecialUnitMove` (ArmyData.cpp5415), and the existing normal
movement/budget/path/turn resolver. AI-071/074/075 are parent-assigned findings.

The explicit server profile does NOT copy MAD's maximum-MP reset, implicit cargo
unload or automatic physical regrouping. It uses ACTUAL current ordinary owned
cohort MP/fuel and a normal observer-known flight route. This is an approved
resource adaptation, not an invented original-source defect. Strict squared
source targeting range `(DB MaxMovePoints/100 - 5)^2 > squaredDistance` remains.
A typed intent is NOT a historical `SetTargetCity` assignment.

## Stable ordinary API

- `rules.NativeNuclearAttackVersion = "ctp2-source-nuclear-flight-intent-v1"`.
- Fresh explicit `RuntimeRules.NativeNuclearAttack *RuntimeNativeNuclearAttack`:
  `Version`, `ConstSourceSHA256`, raw `NonSpaceFuelCost`.
  `CompileNativeNuclearAttackPolicy(Const.txt bytes)` admits actual source fuel
  units; ordinary import/old pins remain omitted. Native `ORDER_MOVE` must close
  against its exact zero-Gold/100-Move/event/pretest definition.
- `engine.NativeNuclearAttackRequest{UnitID, TargetCityID, TargetTileID}`.
- `PreflightNativeNuclearAttack(ctx,state,actor,request) error` is PURE canonical
  authority; `PrepareNativeNuclearAttack`/`Check` reuse observer/resource indexes.
  No Apply, RNG, IDs, hidden protection/outcome DTO or resource consumption.
- Preflight admits current OPEN MANAGEMENT/INTENT plus current owned/public
  mechanical facts. It is NOT physical timing permission or a future-resource
  promise. A hybrid planning intent can wait; the ordinary hostile command still
  cannot execute/queue during planning. Foreign/closed conflict is not bypassed.
- Actual ordinary `CommandNuclearAttack` uses the SAME guard, real shared normal
  movement prefixes/current budgets, final physical target intercept, declaration
  of war, actual fizzle/consumption or normal blast. Other top members move to the
  actual approach cell; they are neither teleported nor debited for the final
  missile-only intercept. Cargo must first ordinarily disembark.
- The command is HOSTILE in normal simultaneous/hybrid policy. Queue admission
  uses pure preflight, not cloned pre-execution. Actual resolver rechecks current
  exact target/cohort/resources. Parent/DIP own canonical deferred records and
  turn hooks; no DIP-private unit target state or source-phase completion claim.

Controller/public quotes use only already authorized targets and the same guard.
Private city immunity is deliberately absent from preflight and is consulted only
by actual accepted mechanics. Missing current route/target observations remain
unavailable, never a hidden census or free per-candidate immunity probe.

## Actual outcome provenance

New nuclear body/rejection evidence carries optional
`ExecutionVersion = rules.NativeNuclearAttackVersion`, preserving exact
`target_city_id` in the normalized request. Legacy execution-version omission
retains its OLD request semantics and strips this formerly ignored field.
`NormalizePhysicalCommandExecution` closes both. Accepted fizzle remains an
attempt with direct actual consumed-unit evidence, not goal success or a past
assignment. Root identity/generation/attempt/CAS and authenticated event claims
remain parent/DIP-owned integration gates, not conferred by this component.

## Checked component evidence and limits

Executed missing-API RED then actual source-bound tests: strict range equality,
current MP/fuel without reset, exact city/tile identity, cargo no-unload, pure
protection noninterference, both controllers' actual flight/fizzle/blast,
canonical restart, ordinary simultaneous queue != execution, hybrid management
intent != hostile action, real hybrid owner-conflict execution, stale mechanical
rejection, exact native body journal and unchanged legacy request normalization.
Affected package full/race/vet pass. Source fixtures use actual 100 fuel units,
100 air cost, MaxMove1000 and literal protected approach/witness budgets.

This is NOT activation, the complete native controller, all45-family closure,
whole-game/replay-terminal or whole-turn huge-map acceptance. Full generic V2,
all other task families, lifecycle/history authority and parent phase integration
remain required. Routing uses bounded/cancellable owner/public prepared indexes;
no whole-turn performance claim is made.

## Shared ordinary approach fuel/refuel/crash checkpoint

The temporary zero-fuel escort refusal in6f3a2e8 is superseded by actual shared
ordinary movement debit/refuel/crash. Both ordinary MOVE and the nuclear physical
APPROACH use `nativeUnitMoveBudget` and the SAME actual
`deductNativeUnitMoveCost`/normal removal pipeline. NoFuelThenCrash controls fuel
use; raw NonSpaceFuelCost is once per call, source sint32 (no fractional truncate).
Actual cargo/city/completed owned-airfield refuel restores source MaxFuel and
sets movement0 at that step; crash removes the actual unit/cargo through ordinary
callbacks for BOTH controllers, with no RNG/IDs or robot survival exemption.

Pure flight preparation uses ONLY current own/public visible refuel facts, never
hidden facilities/protections, trial mechanics, RNG or predicted-outcome DTOs.
Known escort crashes can be accepted, and actual chosen-weapon prefix crash is an
accepted fizzle, not fake detonation/completion. Refuel that stops a full flight
at0MP cannot promise further movement; ordinary movement/refuel first may be
needed. Final chosen-weapon intercept remains the approved b52 resource
adaptation, not a new target refuel/escort teleport: source
ArmyData5189 CheckSpecialUnitMove runs BEFORE normal FinishMove/DeductMoveCost6038.
Final consumed weapon at0fuel is distinct from an illegally surviving escort.

Source city-owner omission in CheckForRefuel is interpreted WITH actual normal
occupancy/capture permission (CellUnitList495 and shared move guard), not as a
new friendly-only balance rule. Current ordinary new-turn ResetMovement refuels
without retaining the midstep movement0 (source UnitData594–636); legacy profiles
retain prior semantics. Full source all-family/space/transit order/whole-turn
acceptance and actual own lifecycle journal remain OPEN integration work.

## Parent integrated current-effect review

Parent actual ordinary MOVE RED exposed stale flat Airport permission after the tile terrain lost its source Airport effect. Shared currentNativeImprovementEffect(runtime,id,terrain) now distinguishes missing profile/record (UNKNOWN/error) from known no applicable effect (NONE); actual fuel, year reset and prepared nuclear budgeting use the CURRENT effect. A real source-current airport can refuel even if its old flat snapshot says false. Missing critical zero-fuel refuel knowledge rejects atomically; irrelevant missing refuel knowledge does not block an adequately fuelled approach. NativeUnitFuel's old own-airfield fixture now supplies actual source PW data. Initial test drafts guessed wrong constant/helper names and compared error-returned zero State rather than the untouched input; those were fixture errors, not product defects or original CTP2 flaws.

Evidence `/tmp/ctp-native-refuel-current-effect-{runtime-red,green,expanded-green}.log`; raw native values/cloner correction in native-action-values.md. Full selected/actual TEMP PostgreSQL, six affected race suites, vet and exact435 freeze pass (`/tmp/ctp-native-coeff-fuel-final-{all,race,vet}.log`), normal unchanged hook. This remains shared bounded mechanics, NOT all45 orders, complete source turn callbacks/locked historical authentication or full native game/huge-turn acceptance.

### Selected-unknown fuel mutation guard

Worker34cf review correctly caught an integration omission: post-step fuel debit could occur before the later removal hook refused selected-but-missing physical authority. Parent independently reproduced the actual mutation RED, then restores nativePhysicalMutationEnabled BEFORE any fuel/MP write in deductNativeUnitMoveCostWithRuntime. The callback now fails without any partial debit, not merely relying on outer command rollback. Test TestNativeUnitFuelSelectedUnknownCannotDebitBeforeRemovalAdmission and `/tmp/ctp-native-fuel-selected-unknown-parent-{red,green}.log`; full selected/actual-PG suite, full engine race, vet and exact448 freeze pass (`/tmp/ctp-native-fuel-selected-unknown-{all,race,vet}.log`). This is a Go integration guard defect, not a new original CTP2 flaw or all-family completion claim.
