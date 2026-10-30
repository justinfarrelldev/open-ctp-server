# Actual native personality assignment — constructor dependency

## Source and scope

`ai/diplomacy/diplomat.cpp:467–486` (`Diplomat::Initialize`) selects the actual civilization's MalePersonality when actual gender is GENDER_MALE, otherwise FemalePersonality. It does not choose from leader-name spelling, palette, alphabetical player order or a generic fallback. Released `civilisation.txt` keys are `CIV_PERSONALITY_MALE` / `CIV_PERSONALITY_FEMALE`. Actual Vandals construction explicitly passes GENDER_MALE (`gs/utility/gameinit.cpp:1262,1966,2125`). Ordinary source pointer/index safety and missing-data checks are retained without an invalid-record0 fallback.

This is a real immutable data/first-participant constructor dependency, NOT complete native constructor chronology, neutral-late-birth wiring, full read/locked gateway source admission, or activated controller. Missing old identities remain unknown. The actual new-game profile will be selected only after whole-controller acceptance.

## APIs

- Optional `rules.RuntimeRules.NativePersonalities` (`RuntimeNativePersonalities`): explicit version `ctp2-source-civilization-personalities-v1`, actual AI catalog hash, civilization source-byte hash and complete closed `{ID,Male,Female}` records. `ImportNativeCivilizationPersonalities(raw, program)` validates actual referenced Personality records against the immutable admitted program. `ValidateProgram` repeats that closure at real construction. It uses the existing released-format raw game-data parser, not the typed AI-schema parser. No default import/activation or original-asset writes.
- `Personality(civilization, gender)` requires exact existing ID plus explicit `rules.NativeGenderMale` / `NativeGenderFemale`; omitted gender does not mean male. Canonical sorted lookup changes no native personality ordinals. Static mapping data does not disclose an opponent's private current strategy/coefficient state.
- Optional `engine.Nation.NativeIdentity *NativePlayerIdentity` (`ctp2-source-player-identity-v1`) stores actual GameID/PlayerID/NationID/NativeIndex/CreatedTurn/CivilizationID/Gender/PersonalityID/RulesHash/CatalogHash. Closed required fields reject duplicate/null/unknown values. Canonical validation binds the record to its actual participant, political index, civilization, current rule/catalog pins and the matching source gender mapping. Normalization owns the optional pointer.
- `InitializeNativePlayerIdentity(state*,actor,gender,program)` is an explicit new-game boundary: revision/event0, turn1, no cities/old work/trace, existing actual native index and exact source closure. It creates no resources, RNG, IDs, fake callbacks or fabricated historical events. Repeat/late/missing-index/unknown-gender/foreign-program initialization rejects without mutation.
- `OwnNativePlayerIdentity(state,actor)` is canonical-side only: returns an independently owned actual record or nil unknown. The controller must receive an owner-authorized DTO, never State. `NativePlayerIdentityHash(record)` is a canonical identity binding, NOT authentication of a caller's record. Actual authoritative state/source validation remains mandatory.

The private late-birth helper has NO public old-save migration API. Actual neutral creation/error propagation, saved latent-template ownership, own DTO and source-admission wiring remain required before activation. Do not call the fresh initializer at founding or infer earlier creation from current observations.

## TDD / review evidence

- Missing-API RED `/tmp/ctp-native-personality-rules-red.log`, then GREEN `/tmp/ctp-native-personality-rules-green.log`.
- Refactor required JSON-object decoding into common `rules/required_object.go`; connectivity keeps its exact old wrapper/error/wire behavior. Both rules families and exhaustive clone guards pass `/tmp/ctp-native-personality-rules-refactor.log`.
- Source literals use the selected installation's42 civilization records: BARBARIAN male KAHN; GERMAN male STRANGELOVE/female CEASAR; RUSSIAN male STALIN/female STRANGELOVE. Actual selected catalog references are checked, not presumed authentic retail/vendor provenance.
- Engine missing-API RED `/tmp/ctp-native-identity-engine-red.log`, then GREEN `/tmp/ctp-native-identity-engine-green.log`: both human/AI participants, distinct male/female source choices, actual native creation index rather than canonical sort order, owned getter, canonical reload, repeat/late/missing identity rejection and strict wire/assignment rebinding checks.
- Fixture-only corrections: raw game-data tests originally used typed-AI-style inline fields; corrected to released game-data one-field-per-line layout. Engine fixture deliberately starts player-b before player-a; initial assertions accidentally assumed opposite order/index, corrected to actual fixture creation data. These are NOT original-source bugs or production runtime REDs.

Integration validation: fresh selected-installation `go test ./... -count=1`, affected engine/rules/AI/service/visibility race suites, `go vet ./...`, existing actual disposable PostgreSQL tests and exact345-file production freeze pass. Logs `/tmp/ctp-native-identity-{all,race,vet}.log`; this increment adds no SQL boundary of its own. Normal unchanged hook is retained.

Remaining full-goal gates: actual new-game/latent player creation, own projection/private read/locked source closure admission, source RNG constructor interleaving/retained strategy/diplomacy initialization, all remaining subsystems and complete-game/whole-turn huge-map acceptance. Independent binary/vendor certification stays deferred, not verified.
