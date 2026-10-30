# Actual canonical native research-offer cache

## Shared authority and explicit constructor boundary

Optional `Nation.ResearchOffers` is canonical ordinary nation state, not controller work or an AI-owned eligibility authority. It stores exact original-DB-slot ages/offered bits, JustEnabled, a monotone reset count and explicitly known last-acquired identity. Native metadata is closed/versioned; omitted cache remains UNKNOWN for that actor, even if other actors have caches or prerequisites are known.

`InitializePlayerResearchOffers` is an explicit fresh PLAYER-CONSTRUCTOR API. It requires the admitted default-mod/native-RNG/source-ordinal/minimum profile, a real canonical original RNG, revision/event0/turn1/no cities/no earned or goal progress, active player/nation, and the caller's explicit actual last initial grant (`*string` nonnil; empty means known none). It does not infer that grant from sorted advances, initialize on load or activate itself from a constant. `Player::InitPlayer` (Player.cpp:518–572) supplies source someAdvanceIHave, resets offers and selects the first offered DB ordinal. The new API performs those latter operations, including actual same-stream pruning draws, on an owned state/RNG trial. Source player/constructor/grant ORDER remains the responsibility of the eventual full new-game driver, not canonical lexical player sorting.

Repeated identical actor initialization is a true no-op after canonical restart; rebinding/calling it over later reset history rejects. Failed/canceled initialization returns no state and cannot mutate caller state/RNG, issue IDs/events/resources or fabricate another actor's history. Nil legacy profiles remain unchanged.

## Actual source discovery chronology

`Advances::SetHasAdvance` (Advances.cpp:217–233) clears the acquired advance's cached bit on EVERY acquisition. `Player::SetHasAdvance` (Player.cpp:10019+) resets the ENTIRE offered cache only when that acquired advance equals current research. Do not age or reprune unrelated gifts/steals. The new common `recordNativeResearchDiscovery` follows that distinction through actual earned research, accepted ruin acquisition after movement and accepted ordinary technology theft. Current-target external acquisition resets progress/continues research; unrelated acquisition clears only its bit and uses no extra offer RNG.

Default continuation chooses the first ACTUALLY OFFERED source DB ordinal, not canonical ID order or every prerequisite-eligible advance. Native advance-goal routing now follows source immediate-field order/last-unmet chain and safe pending-goal/no completed-owned-target policy ([goal evidence](retail-ai-native-research-goals.md)); it does NOT invent default fallback when a native goal remains pending. Ordinary manual research command permission remains distinct from source AI/cache selection, as in `Advances::SetResearching` (1036+). Existing manual prerequisite-based options are not silently replaced by the cache mask.

Under the explicitly new profile, source ending-age eligibility is NETWORK-ONLY (`ResetCanResearch`:493). Shared `CanResearchAdvance` and viewer delegation obey that gate; old pins retain their existing all-mode ending-age restriction. The first new implementation reused that old guard; a runtime RED caught the new-profile single-player mismatch and it was corrected as a GO-port bug, not blamed on the original.

## Atomic mechanics and admitted observation

Round/year/research errors now propagate through BOTH explicit lifecycle and ordinary policy completion. Ruin errors propagate through both entry paths; technology-theft errors propagate through its ordinary body. No overflowing/invalid reset can commit a prefix of discovery, resources, cached bits or global RNG. Reset counter exhaustion is checked, not wrapped. Immutable rule/profile/DB ordinal binding, owned advance/reference closure, supported RNG, field/slot counts, age0..1000, offered-age0/nonowned status, known last-owned acquisition and reset-count/last-acquisition consistency validate on load/command/invariants. Null slots, missing/unknown/duplicate fields and unsupported metadata cannot become zero/false/none. Owned maps avoid quadratic per-slot ownership scans.

Normalization and ordinary owned-state cloning copy cache arrays/last-identity pointers independently. `SnapshotNativeResearchOffers` returns owned bytes, used ONLY for the viewer nation's `ResearchProjection.NativeOffers`. `Available` remains separately advertised ordinary/manual prerequisite options. A viewer with three ordinary options and ONE native offered bit receives that exact distinction, not a fabricated all-available native mask. Foreign caches cannot establish own known history; their private ages do not affect own decision bytes.

## Actual Go acceptance

- Six original DB slots, minimum3, seed123: actual constructor consumes THREE global pruning draws, persists exactly three bits and selects their first source ordinal. Human/AI use the same nation mechanics/global stream, not a controller-specific wallet or RNG.
- Canonical state/RNG restart retains the exact cache and repeated initialization consumes nothing. Other actors remain unknown until explicitly initialized.
- Actual ordinary round completion learns its selected advance, clears that bit and produces reset2 with the exact acquired ID/source next target. With retained fixture ages, three previously withheld choices exactly fill the quota: this reset draws ZERO times, not an invented two-draw fresh-prerequisite reset.
- Actual accepted movement into a private pre-rolled ruin acquires current and unrelated offered advances. Current acquisition resets; unrelated clears only its bit with byte-identical remaining metadata/no additional RNG. Supported ordinary tile/movement/profile validation remains intact.
- Actual ordinary technology theft covers both cases with exactly the body's two existing global draws; this fixture's offer reset needs no additional draw.
- A valid counter-exhaustion fixture begins admitted, attempts real ordinary completion, rejects and preserves original canonical state/RNG bytes.
- Fresh-boundary/missing-last/unowned-last/goal/progress/RNG failures, native cache closed JSON, reset-proof admission RED, actual current-owned network eligibility, returned/normalized snapshot ownership and foreign-byte noninterference pass.

Fixture errors (wrong CompileRuntime value/pointer assumption, private Ruin type/profile and missing configured movement terrain, incorrect fresh-vs-retained RNG-count expectation) were corrected without weakening mechanics. They are not original CTP2 bugs. AI-053's original partial-uint32 copy and uint16 histogram defects remain excluded by the common safe kernel. Logs `/tmp/ctp-retail-ai-research-offer-{cache-red,cache-green,completion-red,cache-review,cache-scoped,age-gate-red,reset-proof-red,cache-all-tests,cache-race,cache-vet,cache-commit}.log`.

## Remaining full-AI scope

The default-mod profile is still explicitly opt-in, NOT inferred/activated by retail import or legacy load. Full source player identities/constructor interleaving/initial-grant producer and full new-game activation are open. Source advance-list/personality/stop-research agreement preference binding, database UI goal aliases and early government/PW/science/research BEFORE new-strategy phase persistence/controller orchestration remain open. This increment implements actual canonical offered-cache initialization/discovery/RNG/restart/owner observation, not the complete retail research controller or whole-game/binary-certified parity. Independent original-binary verification remains deferred.
