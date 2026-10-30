# Actual ordinary own-war timing producer

## Native chronology and explicit pin

`Diplomat::DeclareWar` (diplomat.cpp:1659+) creates the war agreement with start=NewTurnCount::GetCurrentRound and returns without resetting an existing agreement. `AgreementMatrix::GetAgreementDuration` (agreementmatrix.cpp:152) returns current round minus start, NOT plus1; missing/ended agreement returns-1. Consequently a newly declared round has duration0, and the next round has native first-war duration1.

The optional immutable runtime `war_history_version=ctp2-source-owned-war-history-v1` explicitly enables actual ordinary pair dates. Unspecified old pins remain byte-omitted/unmigrated. Closed runtime compilation rejects unsupported versions. No new resource/combat/diplomacy advantage is granted by this observation profile.

## Shared canonical date production

The existing ordinary set-war/hostile-action path now records a new start only on a REAL absent->active war transition under the explicit profile. Repeated declarations/combat cannot reset age. An observed active->peace transition records its end; repeated peace cannot invent a later end. Accepted ordinary peace/union agreement removal shares that path. Redeclaration records a new start while retaining the independently known prior end. Human and AI use the identical writer.

Optional `DiplomaticWarHistory` lives with the ordinary pair relation, so turn-policy war-edge round trips cannot erase it. Nil dates stay independently unknown. In particular an already-active pre-profile war stays unknown through load/repeated set-war; a subsequently observed end does not fabricate its old start. Future/unsupported/unpinned/empty/inconsistent dates reject. Canonical and execution clones own the new pointers. Validation prepares the profile and active-edge index once rather than multiplying full runtime reads/war scans by relation count; legacy no-history states do not allocate that index.

## Owner-only current frame

The versioned viewer DTO exposes a COMPLETE roster of only THAT viewer's active own war edges and dates. Canonical neutral identity, self and absent/inactive slots are excluded; unrelated foreign pairs and their count/order/dates never enter it. The rules projection explicitly advertises the timing pin, and legacy viewers omit all new fields. A complete empty own roster means known no-war; an active edge with nil start remains unknown.

`ObserveGovernorFirstWarFromProjection` derives checked wide durations from these authorized actual dates and uses the same native any-old-war suppression. It neither invents native player ordinals nor substitutes contact age or current regard. The existing ordinal-source kernel delegates to a shared already-filtered own-duration evaluator. A persisted first-war boundary can retain the actual projected evidence; its source pin/time/truth is revalidated and cannot mix with unrelated supplied clock authority or rebind during the phase. No history read mutates work, dates, resources or RNG.

## Actual end-to-end acceptance

The compiled native-city fixture opts in BEFORE any ordinary commands/pins/work are born. Actual founding gives source Z/A order; an ordinary queue creates Z's busy head, then actual set-war records a declaration in round12. The projected producer correctly reports known FALSE for duration0. Real own/enemy passes advance to round13 without dropping the date. Its own projection now produces known TRUE duration1, without supplied clock fixtures.

Exact own city history is reconciled in the existing work batch. The actual observed boundary starts the first-war coordinator; an actual owner replacement query and native choice issue the shared ordinary edit. Canonical reload preserves the real timing evidence, and the actual edit receipt binds the exact new queue identity/operation and source role. Existing normal/first-war multi-city/rejection/CAS/pass evidence remains separate and green.

Additional tests cover repeated declarations, accepted peace/redeclaration, policy round trip/restart, old omission/unrecorded start, invalid dates, clone ownership, human/AI equality, bilateral own rosters, neutral exclusion, unknown/partial/current-old-war suppression and foreign timing byte noninterference. Initial rule fixtures omitted required production records and attempted validation through the serialization-only CanonicalRuntimeDefinitions helper; those fixture/API mistakes were corrected to test actual CompileRuntime admission, not disguised as engine defects.

## Remaining full-AI scope

This closes the live OWNER current-war timing producer needed by the first-war build boundary for explicitly pinned new profiles. Full diplomatic event/motivation/regard/trust/proposal/threat/reaction histories, attack/ended-war clocks, retained intermediate treaty chronology and cross-phase/controller cadence remain open. New-game/import profile assembly and complete retail activation are not claimed. Other native economic/rank/full-cell/buildability producers are still incomplete. Independent original-binary verification remains deferred.
