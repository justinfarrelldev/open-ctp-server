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

## Explicit unfinished refuel/crash checkpoint bound

Source `UnitData::DeductMoveCost531` debits RAW NonSpaceFuelCost once per call,
not Move-scaled. The delivered helper already does this; an additional0/50/100/
200-MP regression passes unchanged. Capability-first admission also refuses
NoFuelThenCrash with generated MaxFuel0; zero capacity must never mean unlimited.

Until the real shared accepted per-step refuel/crash resolver is integrated,
preflight conservatively refuses an approach leaving a living escort/weapon at
zero fuel. The final actual consumed weapon intercept is distinct. This parent-
approved TEMPORARY availability bound prevents surviving zero-fuel privilege;
it is NOT final source fuel/refuel/crash closure or permission to mark the full
native task complete. Final required implementation is actual debit→legitimate
ordinary refuel→zero-MP/crash for BOTH controllers, source cohort/death/journal
chronology, using shared normal mechanics, not a separate nuclear fuel brain.
Source CheckForRefuel's city-owner eligibility still requires precise source/
permission audit; no friendly-only invented balance rule or MAD reset is added.
