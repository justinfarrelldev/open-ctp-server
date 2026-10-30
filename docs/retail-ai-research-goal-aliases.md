# Shared native research DB goal aliases and prepared owner choices

## Source contract

`Player::SetResearchGoal` (Player.cpp:10576–10615) maps units/buildings/wonders/governments to their ONE EnableAdvance index; advances map to themselves. Default/search/orders/resource/concepts/terrain/tile-improvements are ignored. It does not research the first arbitrary conjunction member, test city/buildability/price/obsolete requirements or choose a new goal when none is supplied. Already-owned enabling advances (including the negative no-enable sentinel, which Advances::HasAdvance intentionally treats as owned) do nothing. This port omits unavailable/no-enable/current goal choices and rejects unsupported ordinary alias requests instead of creating bookkeeping noops or record0 goals.

Source root advance numeric indices are not range-checked before `Advances::HasAdvance`, which checks >=1000000 rather than actual m_size. One-past real DB size can read outside its ownership array. AI-058 excludes this hazard using exact typed named-record lookup; negative no-enable sentinel behavior is NOT misclassified as a bug.

## Versioned authority

Optional `RuntimeRules.ResearchGoalAliasesVersion = ctp2-source-research-goal-aliases-v1` requires native offering and pool-preserving research command profiles. It explicitly contracts the complete original SINGLE EnableAdvance-slot representation for unit/building/wonder prerequisite arrays (empty is known no enable); arbitrary conjunction arrays reject. Government already has explicit EnableAdvanceID. Catalog reference closure remains ordinary runtime admission. Aggregate prerequisite fields are bounded like native offering; overlimit activation has a runtime RED. Merely importing records does not activate/migrate existing games or the old research command profile.

`ResolveResearchGoalAlias` uses exact DB kind + record + actual enabling advance. Wrong-kind records, unknown IDs, unsupported databases, no-enable and ambiguous arrays cannot become goals/record0. Source conversion has no buildability gate: a unit currently prohibited by government can still select its enabling-advance research goal.

`set-research-object-goal` is a registered ordinary engine/lifecycle/barbarian/HTTP command with closed required `database` and `record_id` fields (singular kinds: unit/building/wonder/advance/government). It requires active authenticated actor, explicit profile and ACTUAL native offered cache; missing history cannot downshift to fresh legacy eligibility. Duplicate/null/unknown fields and advance_id/actor injection reject. Resolved advance is derived only from the pinned DB; event terms include original kind/record and actual resolved advance. Existing native goal routing and science-pool behavior execute through the shared setResearchGoal implementation, with no AI branch/resources/RNG. HTTP never accepts actor or an alternate advance from the payload.

## Prepared observer production

Previously every native goal menu entry reconstructed complete definitions/ownership maps and independently walked shared chains. The native source route now supports observation-local preparation/memoized results: immediate prerequisite FIELD order first offered, otherwise ONLY LAST unmet/nonself chain; no sorted DFS, cheapest route or global cycle rejection. Actual state changes create fresh planners, not persistent eligibility authority. Each followed node/field is read once across choices; all25000 goals sharing a25000-record chain produce exact A24999 with <=25000 edge reads, not a625M reconstruction/traversal. Existing literal field-order, pending-goal, self-cycle/indirect-cycle, unread-irrelevant-cycle and huge iterative-depth source tests continue passing.

`Inspector.ResearchGoalOptions` reuses actual owner state, prepares that native graph once and emits independently owned advance/typed object choices. Viewer uses the EXISTING inspector, never creates a new whole-map index per choice. Actual native aliases advertise exact ordinary actor/kind/record bodies and contract provenance; foreign goal/progress/target changes cannot affect them. Missing native cache yields no aliases. Previous profiles retain their advance-only menu semantics. Presentation canonical order is not claimed as original lobby/DB policy priority or binary-certified ordering.

## Acceptance and review

Actual fixed seed/current Z-only offered history + source DIRECT prerequisites Z/A + science pool3 gives every DB alias (unit/building/wonder/government/advance) -> goal DIRECT/current Z -> pool3 retained/no RNG -> canonical restart same goal. Both human/AI execute the same body. Existing goal current/owned/unavailable behavior remains. Current-government-ineligible unit alias remains available because buildability is irrelevant. Old profile, missing cache, wrong-kind/unknown/unsupported/extra/duplicate/null field requests reject without changing caller canonical bytes. Actual viewer all5 kinds and HTTP terms/actor-binding tested.

Profile/body/planner/options compile-time REDs are missing-API evidence, not runtime source defect observations. Overlimit aggregate alias activation is a runtime RED. The direct-goal missing-cache guard already rejected under existing native research command permission, so that retained GREEN is NOT reported as newly discovered or fixed. No original binary trace was run.

Logs `/tmp/ctp-retail-ai-research-alias-{profile-red,profile-green,body-red,body-green,planner-red,options-red,options-green,bound-red,missing-cache-red,review,all-tests,race,vet,commit}.log`. Source routing algorithm and optional work/caches have the independent verification deferral described in the main plan.

## Remaining scope

These ordinary DB-goal aliases/prepared owner choices complete that source entry point, not constructor activation/interleaved grants, retained early strategy/government/fiscal/research/new-strategy/readiness phase, full research/tax script callback chronology, complete governor or controller. Those broad checklist items remain open. All completed/unsupported research profiles and initial histories remain explicit; no old-save migration or fabricated slot/offer/history is added.
