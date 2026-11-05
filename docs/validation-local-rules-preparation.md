# Validation-local static rules

Performance only. Five audited read-only validators share one owned static rules
graph during a single ValidateState call: trade pool, native movement, native HP,
research stops and research offers. This is not a claim that every other native
validator or source quote has finished its preparation audit.

## Boundary and admission

Preparation is lazy, first requested at the original validator's compilation
point. It compiles the same exact pin with the ordinary strict compiler and retains
that owned result only for this call. The original validator order and every
predicate remain. No world/graph validation result, history, command permission or
CAS/factory approval is cached. No graph is stored in State or shared globally.

Compatible legacy requests still return nil for absent runtime definitions;
strict research validation still performs the original compile, including errors
for missing definitions. A different version/hash/byte pin cannot borrow a prepared
graph and falls back to its own ordinary compilation. Standalone validator wrappers
retain their original admission behavior. All later validation calls start fresh,
especially after borrowed evidence-verifier callbacks. Apply's second admission
is not removed or bypassed.

The five validators and their getters only read the graph. Source advance ordering
returns an owned slice; HP/movement maximums read definitions/effects without
changing them. Preparation has no ID/RNG/SQL/provider callback. Movement/HP inner
bodies are extracted unchanged, not reimplemented. Newer working health authority,
source clocks and variadic admission wrappers remain separate preserved work.
The working tree already had broader eager shared-runtime wiring; integration
preserves that exact existing behavior and seeds the new research preparation
from its owned graph rather than replacing newer profile validators.

## Red / green / refactor

A frozen complete original ValidateState body calls the original standalone
wrappers, independently of the prepared path. A genuine research-stop/research-
offer constructor fixture demonstrates repeated cloning: one owned runtime23
allocations, original full validation139 normal/141 race, prepared44 race. The
gate requires saving at least two complete runtime clones; it does not remove
assertions, histories or validation work.

Complete native/legacy research, HP, movement and trade states plus corrupt schema,
clock, pin/hash/bytes/history/member cases compare exact original errors and input
bytes. A shared graph remains byte-identical after all five validators. Separate
contexts own independent graphs. Compatible/strict empty-pin and changed-pin
behavior match original admission. An actual verifier mutates borrowed pin bytes
without changing the hash; the second validation rejects with no published work,
body, event or RNG prefix, and undoing only the hostile write restores input.

## Verified scope

Isolated1147top/2059named engine normal and517top/956named AI normal pass/no skips.
Relevant310top/516named engine races,893consumer and entire112top/207named service
races (actual TEMP SQL) pass/no skips. AI race inventory:516top/955named pass,
including the unchanged governor evicted history23.49s at original45s/55s bounds.
The full2050-round/>4096-event diplomacy history still times out45s. This is not
full-AI race acceptance, whole-turn latency or native source-history completion.

Allocations are measured for a complete validation call, not SQL/network/whole
turn. Other native validators can still compile their own rules. Retention is
request-local only; there is no additional retained private/world memo. Source
self-review, frozen oracle, final freeze/vet/build/hook and integrated mixed-world
publication evidence live in `plans/checklists/request-efficiency.md` and
`/tmp/ctp-ai-parity-recovery/validation-rules-*`.
