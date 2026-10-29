# Observed native needed-force computation

`retail.ComputeNeededGoalStrength` ports `CTPGoal::Compute_Needed_Troop_Flow` against explicit observer facts, not canonical units/cells/continents. It is a component, not complete matching/task/controller acceptance.

Source branch order is choke → improvement/route → endgame → self-owner-mask city → border → settlement → position strength. The owner predicate is the goal's static Self bit, not a hidden current target lookup. One-agent baseline, per-strategy offensive+defensive/ranged garrison counts, all five double force ratios, NeverSatisfied=9999 and committed-continent transport reset follow source chronology. `Squad_Strength::Set_Pos_Strength` deliberately reverses position defense/attack into needed attack/defense; that inversion matches the strategy ratio comments and is not a source defect.

Known empty positions have one required agent. Missing threat/position/continent information is explicitly unknown, never zero/no army/same continent. Estimated relevant inputs label the result. A known different committed continent independently retains transport despite unrelated unknown relations; no committed agents or known all-same continents clear it. Only an estimated decisive relation affects confidence. Irrelevant absent threat/position facts do not prevent settlement/route baseline results.

`OriginalGoalPolicy.StrengthPolicy` selects exactly one of the six active strategy force blocks and required own-city counts. Actual optional getter availability/base masks and constructor zero fields are preserved. AI-032 excludes null ForceMatch pointers, compound/missing exact-switch modes and uninitialized optional garrison getters; unavailable policy fails explicitly, not by choosing a default/first bit. AI-008 excludes signed16 count wrap and nonfinite/overflow arithmetic; signed valid coefficient/value arithmetic remains intact. `RequiresGarrison` shares the exact source target precedence between projection and validation.

Position strength supplied to this component is ACTUAL authorized position attack/defense before inversion, not already transformed required force. Full opponent-sensitive/observed position-strength production is unfinished. Source review found `CellUnitList::ComputeStrength` never accumulates its defender counter and its surrounding value loop dereferences invalid slots; AI-033 records the excluded behavior and unfinished safe producer. No source counter fix or hidden health/foreign cargo census is claimed from these tests.

## Source fixtures and gates

Missing-API RED `/tmp/ctp-retail-ai-goal-strength-red.log`, strategy binding RED `...-goal-strength-binding-red.log`. Initial binding-test mistakes (indexed record wrapper access and leading-dot source numeric syntax) were fixture errors, not runtime source regressions. GREEN/review `...-goal-strength-green.log`, `...-goal-strength-binding-green.log`, `...-goal-strength-review.log`.

Literal no-RNG branch fixtures use threat7, target strength attack11/defense13/ranged17/value19 and force ratios2/3/4/5/0.5: target attack/defense becomes needed26/33; ranged68/value9.5; bombard10/15/20. Own-city counts2+3/ranged4 remain5/4 and defense21. Empty, missing, mixed target masks, estimated/exact continent reasons, no committed agents, never-satisfied, source optional-mask composition and all six modes are covered. The selected catalog's40 goal force modes all bind to default strategy; literal defensive ratios0.2/0.8/0.2/0.6/0.7 and garrison0/1/1 yield defense8/defenders1/ranged1 at threat10. This is source/data evidence, not independently authenticated executable behavior.

A genuine runtime RED `...-goal-strength-admission-red.log` exposed a malformed garrison sum hidden behind unavailable threat; admission now rejects it before returning unknown. Wide65536 defender/ranged counts, nonfinite products, unknown-but-populated observations, storage bounds, caller ownership, nil/canceled contexts and exact relevant confidence are reviewed.

Full live strength/bid producers, source bid pretests/rally/task execution, multi-action sequencing, persistence/activation, complete-game and huge-map acceptance remain required.
