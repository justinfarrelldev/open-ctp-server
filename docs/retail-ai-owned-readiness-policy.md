# Actual ordinary readiness policy bridge

This is military readiness level selection, not the separate per-unit action-readiness/history producer.

## Source authority

`Governor::ComputeBestMilitaryReadiness` (governor.cpp:3200+) returns the active strategy's ReadinessLevel. Its support-cost/total-production comparison has an EMPTY body. Do not invent demobilization, foreign threat overrides or a support-cost optimizer. Missing ReadinessLevel leaves the original local uninitialized (AI-012); reject unavailable/out-of-range configuration rather than guessing peace or a default level. `Readiness.h:14` maps 0/1/2 to peace/alert/war.

`CtpAi::BeginTurn` (ctpai.cpp:1535+) applies readiness AFTER map analysis, diplomacy and new strategy selection. Government/PW/science/research earlier in BeginTurn use the PREVIOUS active strategy. `OriginalReadinessPolicy` requires effective-record/catalog provenance; the full driver must retain and supply the correctly timed new strategy. This bridge does not move readiness into the earlier government callback or claim that the persistent phase graph is finished.

## Current owner proposal

`CompileOriginalReadinessPolicy` preserves source presence, signed32 admission and explicit zero overlays, then uses the existing source selector. The policy is immutable. It does not consume supplied support/production estimates because that native branch has no effect.

`PlanOwnedReadiness` requires the current owner contract and an explicitly known current readiness level. Empty legacy state is unknown, NOT a guessed native default. Equal current/desired level returns a known no-command result. A change requires the exact ordinary advertised owner/target/body; unknown fields/trailing JSON reject, payload bytes are copied, and the ordinary command remains the only authority for mechanics. Missing advertisement stays unknown. No grants, private readiness authority, economy/foreign roster reads or RNG draws are introduced.

## Acceptance and review

Go RED/GREEN/refactor tests bind original levels0/1/2 to actual ordinary peace/alert/war commands, apply each through the shared engine and canonical restart, then recognize the accepted level without repeating the command. A level2 -> explicit zero overlay proves zero does not disappear as a false/default value. Original support budget0 cannot invent an economy-driven change to a source level. Missing/invalid fields, foreign same-named strategy, cancellation, missing current/contract/advertisement and substituted bodies are rejected or remain unknown appropriately. Actual decision bytes are unchanged by foreign private unit/city canaries, own gold changes or absent unrelated research. Mutating returned command bytes does not mutate the ordinary advertisement.

The initial negative-case fixture left the entire Diplomacy projection absent; its attempted nil dereference was a TEST FIXTURE error, fixed by establishing explicit current peace. It is not a production or original CTP2 defect. AI-012 remains the documented original uninitialized-return exclusion. Logs: `/tmp/ctp-retail-ai-readiness-policy-{red,green,review,all-tests,race,vet,commit}.log`.

This component completes pinned source readiness selection -> current ordinary authority -> accepted restart recognition. Complete native readiness effect chronology, persistent active strategy/phase orchestration, whole-game parity/replay and activated full retail controller remain open; independent original-binary verification is deferred.
