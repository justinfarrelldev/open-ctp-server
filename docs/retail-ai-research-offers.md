# Native retained research-offer selection

## Why prerequisites alone are insufficient

`Advances::CanResearch` (Advances.cpp:468) reads a cached offered-bit array. `ResetCanResearch` (473–677) derives prerequisite/age/mod eligibility, advances retained turns-since-offered ages, prefers newly enabled advances, and prunes the cutoff-age bucket using ordinary RNG. A fresh prerequisite query is NOT this cache. `Player.cpp:563` initializes it; the completed-current-research path at10019 resets it with the acquired advance. Imported old snapshots cannot reconstruct the age history or prior RNG decisions.

`rules.ResetResearchOffers` now ports this state transition as a bounded pure-state kernel with an injected ordinary-transaction RNG callback. Inputs are ORIGINAL DB-ordinal advances, independently known ownership/network-ending-age/mod eligibility, prerequisite ordinals, exact retained ages, minimum choice count and explicit just-acquired ordinal (`-1` means known none). It never sorts by ID or source strategy preference. No serialized offer cache, source-ordinal runtime metadata, actual lifecycle activation or current-research command producer is implied by this kernel.

## Exact source chronology

Owned/age/mod-ineligible advances retain their ages and are unavailable. All prerequisites must be owned; a self-prerequisite explicitly makes the advance unavailable. Eligible just-enabled records get age1000 and increment JustEnabled once per record. Other eligible ages increment once, capped1000. At/below the minimum, all eligible choices survive without RNG.

Above the minimum, descending age counts find the source cutoff. Below-cutoff records lose offered status and increment AGAIN if below1000; retained higher-age groups are untouched. The exact-minimum case draws no RNG. Only the overfull cutoff group draws, with bounds equal to its decreasing live count. Every final offered record's age resets to0. Zero minimum is supported literally, not converted to a default; it normally rejects the age1 group at cutoff1000 with final age2 and no draws, while a max-age group can require draws.

## Original unsafe defects excluded (AI-053)

The source allocates `uint32 possible[]` but calls `memmove(..., p - which - 1)` rather than multiplying by sizeof(uint32). This copies partial IDs, duplicates/stales candidate slots and can prune the same choice repeatedly. Do NOT emulate byte corruption or describe stable correct removal as certified buggy-binary equivalence. Safe removal preserves the relative order of all remaining ORIGINAL DB ordinals. An indexed rank-select live-slot tree implements that corrected behavior in O(log N) per draw, not quadratic suffix copies.

The source age histogram uses uint16 counts. It wraps at65,536 equal-age records; Go uses checked bounded wide counts instead. No original-binary crash or presence of65,536 advances in the released installation is claimed. These are identified source defects and explicit safety exclusions.

All frames validate before RNG; malformed ages/references/identities/just-acquired state and aggregate prerequisite work reject. Limits are1<<20 advances/edges and age0..1000. Cancellation is checked during admission, eligibility and every draw; errors return no publishable partial result. The external RNG itself is NOT rolled back here: callers must use/discard their mechanics RNG trial along with the state transaction, not pass an independent AI RNG.

## Go-only acceptance

Six original slots Z/A/F/H/C/D, min3 and successive rank1 draws produce bounds6/5/4 and exactly Z/C/D, proving safe stable removal with no lexical reorder. Newly enabled records win at age1000 without draws when their count exactly fills the quota. Self-prerequisite/network/mod exclusions, low-cutoff double aging, max-age saturation, zero minimum, explicit below-minimum and malformed/error/canceled RNG branches are tested. All possible stable-deletion histories through seven slots compare the rank-select index against a direct safe slice-delete contract oracle (not original binary evidence). A65,536-record equal-age regression retains exactly65,535 choices with ONE correctly bounded draw, avoiding uint16 narrowing. Aggregate prerequisite work has a runtime RED regression and enforced admission bound.

Review/scale benchmarks: pruning to one choice for1k/10k/100k records took~84µs/1.12ms/13.84ms on the current host; scoped O(N log N) behavior, NOT whole-turn latency/parity evidence. Logs `/tmp/ctp-retail-ai-research-offers-{red,green,bound-red,review,bench,all-tests,race,vet,commit}.log`.

## Remaining implementation

Explicit optional original-ordinal/min-choice/native-RNG profile admission and constant import are now implemented ([profile evidence](retail-ai-research-offer-profile.md)); capturing the constant does NOT establish default mod-callback knowledge or autoactivate a profile. Actual canonical cache initialization at an explicit fresh-player boundary, ordinary earned/ruin/steal current-target reset chronology, actor-only cache DTO and atomic canonical/RNG save/restart/rollback are now implemented ([cache evidence](retail-ai-native-research-cache.md)). Complete source constructor identity/interleaving/activation, DB UI goal aliases (native advance-goal routing is implemented), SetResearch preference binding/stop-research agreement production and full phase/controller integration remain open. Ordinary manual research permission remains separate prerequisite-based authority; under explicit activated actor caches, default continuation now uses actual offered source ordinals. Old pins/cache-absent actors are not silently migrated. Independent original-binary verification remains deferred.
