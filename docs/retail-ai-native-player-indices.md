# Native political player indices and source partner order

## Identity is not palette/civilization/controller

Released `gs/utility/gstypes.h`/`player.h` bound the political player array to32 slots. Ordinary empires occupy1..31; neutral barbarian identity occupies0. `CtpAi::Resize` (ctpai.cpp:1837–1850) scans actual occupied `g_player` slots and sets maxPlayers to highest occupied+1, NOT player-count after deleting gaps. SetResearch scans foreigner slots1 upward, so lexical public ID ordering cannot resolve competing promises.

New optional immutable `RuntimeRules.PlayerIndexVersion="ctp2-source-player-indices-v1"` and optional canonical `Player.NativeIndex` carry that fact. New retail projections pin this profile. Older pins/load metadata remain omitted/UNKNOWN; no existing palette index, civilization DB ID, controller type, snapshot array offset, inferred opponent or sorted old ID is a native political index.

## Actual new-game construction

`InitializeNativePlayerIndices` requires an explicit source-construction roster at fresh revision/event0/turn1. It reserves0 for an actual canonical neutral identity and allocates successive free positive slots in the supplied CREATION order. Missing/duplicate/foreign roster IDs, unsupported pins, capacity overflow, invalid/duplicate/nonneutral0/neutral-nonzero metadata and late initialization reject. Already-complete identical assignments are a true restart no-op; rebinding or filling old partial identities from a snapshot rejects.

`internal/game/start_gameplay.go` now records the actual ordinary player creation order and initializes empire indices AFTER the neutral/barbarian policy template is initialized. That policy may be latent (no active neutral actor yet); `ensureBarbarianActor` assigns the reserved0 at its actual later birth without reindexing empires. This is fresh assignment at the creation callback, not reconstruction from a later canonical slice. The host's existing account-sorted constructor chooses a deterministic permissible seat allocation; this is explicitly NOT independent certification of an original multiplayer lobby's seat assignment/random order. New source political slots differ from palette slots (human first native1/color0). No IDs/events/resources/RNG are allocated by index assignment.

Controller takeover, departure and gaps do not renumber actors. Canonical JSON/ordinary owned-state/normalization clones preserve independently owned index pointers. Dynamic deletion/reuse/new-player spawning across the complete original game lifecycle remains part of full controller/runtime reconciliation, not claimed finished here.

## Public observer and research-stop ordering

Public `PlayerIdentity.NativeIndex` and RulesProjection version retain exactly assigned values, independently cloned. The already-public participant roster is unchanged; no hidden foreign armies/cities/stats are enumerated. Nil remains nil when viewing old/partial state. Public/native metadata validates against pin/version/range/neutral/unique identity; color/controller fields never become ordering evidence.

The observer research-stop selector now chooses the matching promise with lowest ACTUAL known native partner index, preserving source first-slot behavior even when relation records or canonical public IDs are ordered differently. Only relevant matching partner indices are needed; unrelated missing identities do not block a result. When a needed index remains unknown, all still-possible first-stop outcomes must agree, or the decision remains UNKNOWN/PartnerOrderRequired. Known occupied slots also constrain missing positions: known own1/partner2 proves that partner2 precedes any unknown partner when no earlier positive slot is free; irrelevant missing later identity cannot suppress that proof. This partial-knowledge case has a runtime RED regression. No fake slot1 or lexical tie-break is introduced.

## Source-first Go evidence

- Explicit constructor order B/A -> actual political B1/A2 despite canonical ID sorting. Canonical restart is byte-identical; a changed order rejects rebinding; departure/controller changes retain the gap and cloned pointer mutation cannot modify source state.
- Actual neutral actor receives0, not the first human/palette0; the latent policy's real actor-birth callback has an additional runtime RED and now assigns0 when it materializes later. Source32-slot capacity and future/unpinned/duplicate/negative/out-of-range metadata reject safely.
- Actual ordinary game constructor with reversed input players still allocates its known creation order account7/native1/color0 and account9/native2/color1; durable reload retains indices. Old pin omission remains nil.
- Public projection source C/A/B -> C1/A2/B3 survives ID sorting and returned-pointer mutation; missing fields are never reconstructed.
- Actual source player creation own1/zzz2/enemy3, accepted old enemy promise,21 REAL ordinary year completions, accepted new zzz promise: zzz's age0 block wins BEFORE enemy's age21 permit despite enemy being lexical-first/accepted-earlier. Already-owned A leaves known no-choice. Reversing matrix snapshot rows cannot change it; removing real zzz identity returns unknown rather than an ID sort.

The initial neutral test used an ID/nation called neutral without the engine's actual neutral/barbarian identity, correctly triggering canonical faction validation. The fixture was corrected to the provisioned barbarian identity, not by weakening classification. An unavailable PlayerEliminated test token was likewise corrected to the existing PlayerLeft lifecycle; neither is blamed on original CTP2.

Logs `/tmp/ctp-retail-ai-native-player-{index-red,index-green,index-review,start-red,start-green,stop-order-red,stop-order-green,partial-red,neutral-red,all-tests,race,vet,commit}.log`.

## Remaining full-AI scope

This completes versioned fresh political-slot assignment/current public observation and known native research-stop partner ordering. Full original new-game constructor interleaving/RNG activation, civilization DB ordinal facts, dynamic spawn/deletion/reuse scheduler/goal reconciliation, strategic/diplomatic consumers and whole-controller phase graph remain open. Other explicit research profiles are NOT autoactivated by this identity pin. Independent original-binary verification remains deferred.
