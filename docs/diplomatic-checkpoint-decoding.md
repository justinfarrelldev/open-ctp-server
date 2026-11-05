# Pure diplomatic checkpoint representation preparation

## Exact scope; never authority

The previous complete negotiation-history race profile attributed about2.27
sampled CPU seconds to strict canonical controller-envelope target decoding.
`persistentDiplomaticRecordFromRoot` repeatedly decodes the same private component
before its ordinary source replay. A narrowly typed memo now prepares only the
strict canonical representation of `persistentDiplomaticCheckpoint`.

Every call still checks current context, input/envelope bounds, base64/checksum
through the existing owned envelope preparation, and final cancellation. Misses
retain the original strict decoder, unknown-field/trailing rejection and complete
canonical reserialization equality. Hits require the exact complete decoded bytes
and return an independent JSON-semantic owned graph. The target is always a new
local zero record of one fixed internal type. Generic arbitrary/custom/prepopulated
target decoding is NOT cached or waived; its common envelope preamble is merely
factored without changing error order.

**No actor, turn, revision, world, work-CAS, rule/program, birth, source-factory,
replay or domain decision is cached.** `persistentDiplomaticRecordFromRoot` still
replays and validates current turn on every call. Public loading/preparation still
compares actual source policy, identities and trusted source bindings, and ordinary
transaction/CAS remains. Cache entries can contain parseable but invalid domain
state: tests prove a warm fabricated record/current actor/game/turn/rules/catalog
still rejects in the ordinary domain path. This is not native activation.

## Ownership and memory

FIFO4 entries /8MiB additional conservative retained accounting; hits do not
refresh lifetime. Entries own exact keys and independent typed graphs; eviction
clears map/slice references, concurrent readers may finish their own detached
copies safely. Errors, late-canceled misses, disabled/oversized/unsupported shapes
are not retained. Cold copy/accounting cost is explicit, not free.

Serialized byte count is NOT called a typed-heap bound. Accounting includes root
inline storage, the complete key, every string and pointer allocation, and slice
backing capacities, recursively, using2*payload+64 per allocation as a conservative
allowance for ordinary allocator rounding/metadata. Aliases deliberately double
count. Actual copied output is remeasured before retaining. Maps/interfaces,
private fields, unknown codecs and excessive reflection depth default to uncached
fallback. Fixed model type/index plans contain no gameplay values. In-flight caller
copies and runtime fixed map/type metadata are distinct from retained payload;
this is not a process RSS cap. Existing controller root/envelope8MiB preparation
is separate; this memo can additionally retain up to8MiB of private representation.

RawMessage retains stdlib JSON codec semantics. The only other admitted nonnil
custom codec is the internal closed three-boolean DiplomaticEventEvidence decoder;
it has no callbacks/global state, and the shared copier STILL invokes it. Its AST
body and absence of encoders/text codecs are pinned by an audit test. Unknown
future codecs are not automatically permission to cache. Nil custom pointers
retain no payload and stay nil. New working NativePacts fields participate through
the shared copier and heap/type traversal rather than a handwritten field list.

## Red / green / refactor

Runtime RED: repeated original and proposed typed decode both415 allocations.
First cache missed because nil optional codec pointers were conservatively
uncacheable; corrected nil handling plus reviewed evidence codec yields187 hot
race allocations versus about421-425 original. Independent complete original
preamble/strict-target/canonical/error oracle, deep ownership, malformed envelopes,
strict-target attacks/current bounds/cancellation, FIFO/accounting/oversized/error
retention/concurrent eviction and genuine current source-replay negatives pass.

Initial cold traversal allocated per reflected field:5110 allocations vs415 old
and187 hot. A new runtime cold budget RED caught this before publication. Fixed
immutable type/index plans and scalar backing accounting reduce it to about
611-620 without changing the budget (old+hot+64) or omitting retained data.

The representation fixture is synthetic, not a locked source birth/history. The
current-binding negative uses the actual retained constructor/checkpoint path.
No original CTP2 bug is introduced/preserved or flaw count changed by this Go-only
processing optimization.

## Measurements and limits

Three30-iteration samples (first cold miss amortized into hot benchmark):

| Decode | CPU | Bytes | Allocations |
|---|---:|---:|---:|
| Original strict complete target |529-624us|267-275KB|416|
| Hot owned representation |118-125us|91KB|201 (fully warm runtime187)|
| Cold new memo |771-1049us|354-359KB|611-612|

Cold processing is slower and retains an extra private graph. This is a repeated
representation tradeoff, NOT universal request, SQL, full-turn or full-AI latency
acceptance. The complete2050-round diplomacy race STILL times out at the unchanged
45s test /55s outer deadline. No history/restart/assertion was shortened or deadline
increased. The resumed cold toolchain's initial outer compile timeout is a failure,
not a race pass; its warm unchanged-parent rerun also reaches45s timeout.

Focused proof races pass three times; differential fuzz ran only7executions/6s,
very limited rather than broad fuzz acceptance. Complete AI normal passes536 top
entries/984 named cases (534 tests plus2 fuzz baselines), no skips;533/977 named AI
race inventory passes apart from the explicitly failing complete history. All405
top/1123 named visibility/HTTP/events/store/service races use actual TEMP SQL, no
skips. Current mixed-source12top/17named private/source/callback races, working
nonnil NativePacts memo ownership, all8 HTTP/cell SQL mode/cohort cases and working
freeze673 pass. Isolated freeze557, vet/build and unchanged normal hook pass.
The complete parent parity/default activation and full-AI race gate remain open.
Evidence is now durable under
`/home/justi/Projects/open-ctp-ai-recovery/evidence/checkpoint-decode-*` because
previous temporary evidence/worktrees were lost during the environment restart.
Committed tests/source remain authoritative; historical deleted logs are not
fresh verification. The user's exact Taskfile `run-direct` addition is included;
`task --dry run-direct` verifies it without launching a server.

Remaining performance/provider/fog/planning/queued ownership and all9800 whole-turn
gates remain open. User reaffirmed performance FIRST, then combat using the complete
client `CTP2-combat-fully-explained.md`, then the unchanged entire AI-parity goal.
Client code remains user-owned/read-only. No deployment or goal-completion claim.
