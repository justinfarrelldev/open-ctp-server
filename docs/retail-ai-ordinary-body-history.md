# Actor-only ordinary scalar body history

## Purpose / source

`CtpAi::BeginTurn` runs early government/PW/science/research before strategy selection and readiness afterward. Restart cannot infer that an earlier command succeeded merely because its value currently matches; later ordinary commands may overwrite it. This increment is metadata/authority plumbing for that lifecycle, **not a completed/activated retail controller** or new mechanics permission.

An explicit fresh `InitializeAIOrdinaryBodyHistory` captures optional canonical `AIControlState.OrdinaryBodyHistoryVersion = ctp2-ai-own-ordinary-bodies-v1`. Revision/event0, turn1, no cities/work/transient history are required; no old-save migration or invented prior history. Unsupported versions reject. The existing private control protocol alone does not activate the family.

## Actual producer and privacy

Only successful shared `applyValidatedMutation` bodies produce facts for their actual AI owner. Closed supported family: government, PW, science, research, readiness. Each records actual execution turn, command identity/type, exact normalized typed scalar request and body event/payload. The shared body functions encode these validated requests; ignored caller fields/private work are never copied. No generic command.accepted/queued inference and no extra events/IDs/resources/RNG. Suppressed/rejected trial, stale CAS and planning acceptance cannot publish successful body evidence. Existing trace trial/round clone and final accepted event coupling retain intermediate body chronology. Simultaneous resolution's actual shared execution turn is retained (the test bodies execute at2, not planning turn1).

The new bounded actor family reuses32-parent/128-entry+lookahead/8MiB read bounds and fixed-frontier/gap/partial-parent contracts. SQL filters the owner BEFORE ordinals; foreign identities/payloads/counts/global ordinals stay out. Strict service admission requires explicit version in the SAME canonical snapshot as actor/frontier admission (optional shared family authorize hook), matching body-event/type, exact supported payload shape and actual own dates. JSONB whitespace is normalized without losing integers. A missing old family stays unavailable, even at an empty frontier.

## Evidence and limitations

- Missing-API engine RED: `/tmp/ctp-retail-ordinary-body-red.log`.
- Missing-API service/source RED: `/tmp/ctp-retail-ordinary-body-service-red.log`.
- Fixture corrections, NOT port/source bugs: initial fixture lacked nations; simultaneous body turn expectation corrected from planning1 to actual2. Neither is claimed as source RED.
- All five actual shared bodies, queued-acceptance exclusion, overwritten scalar chronology, canonical reload, rejected mechanics/stale CAS/no-RNG, caller-proof discard, ignored-field privacy and deep-copy ownership tests pass. These supplemental invariants were already GREEN once APIs were implemented; no sabotage to manufacture RED.
- Actual isolated PostgreSQL16: ordinary command -> accepted event JSONB -> actor SQL -> strict typed admission, unchanged bytes/count/order under foreign canary insertion, and rolled-back transaction absence. This is database-boundary evidence, **not independent retail verification**.
- Full selected-installation/actual PostgreSQL suite, affected race suites, vet, exact305-entry freeze and unchanged normal hook are required for this commit; lane checklist tracks them.

The early-cadence consumer/outcome recovery and complete driver orchestration still require integration. This journal does not implement diplomatic/task/non-scalar result families, infer missing historical rejection, advance controller work on a read, or claim full scheduler/complete-game acceptance. Independent original-binary/vendor certification remains deferred/unverified.
